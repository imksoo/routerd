// SPDX-License-Identifier: BSD-3-Clause

package main

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/miekg/dns"

	"github.com/imksoo/routerd/internal/stringutil"
	"github.com/imksoo/routerd/pkg/api"
	"github.com/imksoo/routerd/pkg/daemonapi"
	"github.com/imksoo/routerd/pkg/dnsresolver"
)

type zoneTable struct {
	mu    sync.RWMutex
	zones map[string]*zoneData
}

type zoneData struct {
	ResourceName string
	Name         string
	TTL          uint32
	DHCP         api.DNSZoneDHCPDerivedSpec
	DNSSEC       api.DNSZoneDNSSECSpec
	Records      map[string]zoneRecord
	PTR          map[string]string

	authoritativeLeases bool
}

type zoneRecord struct {
	Hostname string
	IPv4     []string
	IPv6     []string
	TTL      uint32
	Source   zoneRecordSource
}

type zoneRecordSource uint8

const (
	// Numeric order is the reload merge priority. Do not reorder without
	// updating CopyDynamicFrom's precedence contract.
	zoneRecordSourceOldSticky       zoneRecordSource = 10
	zoneRecordSourceStickySnapshot  zoneRecordSource = 20
	zoneRecordSourceActiveEvent     zoneRecordSource = 30
	zoneRecordSourceActiveLeaseFile zoneRecordSource = 40
	zoneRecordSourceReservation     zoneRecordSource = 46
	zoneRecordSourceStatic          zoneRecordSource = 50

	// A newly received event is newer than the lease file loaded into the
	// current table, but becomes a retained event below the newly read lease
	// file when it crosses a reload boundary.
	zoneRecordPriorityLiveActiveEvent zoneRecordSource = 45
)

type dhcpLeaseEvent struct {
	Action   string `json:"action"`
	IP       string `json:"ip"`
	Hostname string `json:"hostname,omitempty"`
}

func newZoneTable(zones []dnsresolver.RuntimeZone) *zoneTable {
	// Start the control socket even if dnsmasq has not created its file yet.
	table, err := buildZoneTable(zones)
	if err != nil {
		slog.Warn("DNS lease import pending", "error", err)
	}
	return table
}

func buildZoneTable(zones []dnsresolver.RuntimeZone) (*zoneTable, error) {
	table := &zoneTable{zones: map[string]*zoneData{}}
	var leaseErr error
	for _, runtime := range zones {
		spec := runtime.Spec
		name := dns.Fqdn(stringutil.FirstNonEmpty(spec.Zone, runtime.Name))
		ttl := uint32(spec.TTL)
		if ttl == 0 {
			ttl = 300
		}
		zone := &zoneData{
			ResourceName: strings.TrimSpace(runtime.Name),
			Name:         name,
			TTL:          ttl,
			DHCP:         spec.DHCPDerived,
			DNSSEC:       spec.DNSSEC,
			Records:      map[string]zoneRecord{},
			PTR:          map[string]string{},

			authoritativeLeases: runtime.AuthoritativeLeases,
		}
		for _, record := range spec.Records {
			zone.addRecord(record.Hostname, record.IPv4, record.IPv6, uint32(record.TTL), zoneRecordSourceStatic)
		}
		zone.rebuildStaticPTR(spec.Records)
		if spec.DHCPDerived.LeaseFile != "" {
			if err := zone.loadDnsmasqLeases(spec.DHCPDerived.LeaseFile); err != nil {
				leaseErr = errors.Join(leaseErr, err)
			}
		}
		for _, record := range runtime.DHCPHostRecords {
			zone.addRecoveredLease(record)
		}
		table.zones[name] = zone
	}
	return table, leaseErr
}

func (t *zoneTable) ZoneCount() int {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return len(t.zones)
}

func (t *zoneTable) CopyDynamicFrom(old *zoneTable) {
	if old == nil {
		return
	}
	type dynamicRecord struct {
		zoneName string
		record   zoneRecord
	}
	var records []dynamicRecord
	old.mu.RLock()
	for zoneName, zone := range old.zones {
		// The new file and hosts snapshot already describe the promoted node.
		// Copying old events back would resurrect removed names and PTRs.
		if next := t.zones[zoneName]; next == nil || next.authoritativeLeases {
			continue
		}
		for _, record := range zone.Records {
			switch record.Source {
			case zoneRecordSourceActiveEvent:
				records = append(records, dynamicRecord{zoneName: zoneName, record: cloneZoneRecord(record)})
			case zoneRecordSourceStickySnapshot, zoneRecordSourceOldSticky:
				cloned := cloneZoneRecord(record)
				cloned.Source = zoneRecordSourceOldSticky
				records = append(records, dynamicRecord{zoneName: zoneName, record: cloned})
			}
		}
	}
	old.mu.RUnlock()

	t.mu.Lock()
	defer t.mu.Unlock()
	for _, item := range records {
		t.zones[item.zoneName].mergeRecord(item.record)
	}
}

func cloneZoneRecord(record zoneRecord) zoneRecord {
	record.IPv4 = append([]string(nil), record.IPv4...)
	record.IPv6 = append([]string(nil), record.IPv6...)
	return record
}

func (t *zoneTable) Answer(req *dns.Msg, refs []string) (*dns.Msg, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	if len(req.Question) == 0 {
		return nil, false
	}
	q := req.Question[0]
	for _, zone := range t.selectedZones(refs) {
		if msg, ok := zone.answer(req, q); ok {
			return msg, true
		}
	}
	return nil, false
}

func (t *zoneTable) selectedZones(refs []string) []*zoneData {
	if len(refs) == 0 {
		out := make([]*zoneData, 0, len(t.zones))
		for _, zone := range t.zones {
			out = append(out, zone)
		}
		return out
	}
	var out []*zoneData
	for _, ref := range refs {
		name := refName(ref)
		for _, zone := range t.zones {
			if zone.matchesRef(ref, name) {
				out = append(out, zone)
			}
		}
	}
	return out
}

func (z *zoneData) matchesRef(ref, name string) bool {
	zoneName := strings.TrimSuffix(z.Name, ".")
	refName := strings.TrimSuffix(name, ".")
	rawRef := strings.TrimSuffix(ref, ".")
	resourceName := strings.TrimSuffix(z.ResourceName, ".")
	return zoneName == refName || zoneName == rawRef || resourceName == refName || rawRef == "DNSZone/"+resourceName
}

func (t *zoneTable) ApplyLease(lease dhcpLeaseEvent) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, zone := range t.zones {
		if len(zone.DHCP.Sources) == 0 {
			continue
		}
		switch lease.Action {
		case daemonapi.DHCPLeaseActionRemoved:
			zone.deleteDynamic(lease.IP)
		default:
			zone.addLeaseWithPriority(lease, zoneRecordSourceActiveEvent, zoneRecordPriorityLiveActiveEvent)
		}
	}
}

func (z *zoneData) answer(req *dns.Msg, q dns.Question) (*dns.Msg, bool) {
	name := dns.Fqdn(strings.ToLower(q.Name))
	if strings.HasSuffix(name, z.Name) {
		msg := new(dns.Msg)
		msg.SetReply(req)
		record, ok := z.Records[name]
		if !ok {
			// RFC 4592 style wildcard: with no exact match, walk up toward the
			// zone apex looking for a "*" record at the closest enclosing label.
			for rest := name; ; {
				idx := strings.IndexByte(rest, '.')
				if idx < 0 {
					break
				}
				rest = rest[idx+1:]
				if len(rest) < len(z.Name) {
					break
				}
				if wc, found := z.Records["*."+rest]; found {
					record = wc
					ok = true
					break
				}
				if rest == z.Name {
					break
				}
			}
		}
		switch q.Qtype {
		case dns.TypeA:
			for _, ip := range record.IPv4 {
				msg.Answer = append(msg.Answer, &dns.A{Hdr: dns.RR_Header{Name: q.Name, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: record.TTL}, A: net.ParseIP(ip)})
			}
		case dns.TypeAAAA:
			for _, ip := range record.IPv6 {
				msg.Answer = append(msg.Answer, &dns.AAAA{Hdr: dns.RR_Header{Name: q.Name, Rrtype: dns.TypeAAAA, Class: dns.ClassINET, Ttl: record.TTL}, AAAA: net.ParseIP(ip)})
			}
		}
		if len(msg.Answer) > 0 {
			if z.DNSSEC.Enabled {
				msg.AuthenticatedData = true
			}
			return msg, true
		}
		if !ok {
			// The name does not exist anywhere in this authoritative zone.
			msg.SetRcode(req, dns.RcodeNameError)
		}
		// Otherwise the name exists but has no record of the queried type
		// (NODATA): keep NOERROR with an empty answer so a dual-stack client
		// does not treat the whole name as nonexistent (e.g. an AAAA query for
		// an A-only record must not poison the A lookup via negative caching).
		if z.DNSSEC.Enabled {
			msg.AuthenticatedData = true
		}
		return msg, true
	}
	if strings.HasSuffix(name, "in-addr.arpa.") || strings.HasSuffix(name, "ip6.arpa.") {
		target := z.PTR[name]
		if target == "" {
			return nil, false
		}
		msg := new(dns.Msg)
		msg.SetReply(req)
		msg.Answer = append(msg.Answer, &dns.PTR{Hdr: dns.RR_Header{Name: q.Name, Rrtype: dns.TypePTR, Class: dns.ClassINET, Ttl: z.TTL}, Ptr: target})
		if z.DNSSEC.Enabled {
			msg.AuthenticatedData = true
		}
		return msg, true
	}
	return nil, false
}

func (z *zoneData) addRecord(hostname, ipv4, ipv6 string, ttl uint32, source zoneRecordSource) {
	z.addRecordWithPriority(hostname, ipv4, ipv6, ttl, source, source)
}

func (z *zoneData) addRecordWithPriority(hostname, ipv4, ipv6 string, ttl uint32, source, priority zoneRecordSource) {
	if hostname == "" {
		return
	}
	if ttl == 0 {
		ttl = z.TTL
	}
	record := zoneRecord{Hostname: z.recordName(hostname), TTL: ttl, Source: source}
	if ipv4 != "" {
		record.IPv4 = append(record.IPv4, ipv4)
	}
	if ipv6 != "" {
		record.IPv6 = append(record.IPv6, ipv6)
	}
	z.mergeRecordWithPriority(record, priority)
}

func (z *zoneData) recordName(hostname string) string {
	fqdn := dns.Fqdn(hostname)
	if !strings.HasSuffix(fqdn, z.Name) {
		fqdn = dns.Fqdn(strings.TrimSuffix(hostname, ".") + "." + strings.TrimSuffix(z.Name, "."))
	}
	return fqdn
}

func (z *zoneData) rebuildStaticPTR(records []api.DNSZoneRecordSpec) {
	// Repeated hostnames retain their existing last-record-wins behavior.
	// Rebuild after all replacements so a surviving alias still has a PTR
	// when the original PTR owner was moved to another address.
	z.PTR = map[string]string{}
	for _, declared := range records {
		record := z.Records[strings.ToLower(z.recordName(declared.Hostname))]
		for _, ip := range []string{declared.IPv4, declared.IPv6} {
			if !contains(record.IPv4, ip) && !contains(record.IPv6, ip) {
				continue
			}
			if ptr, err := dns.ReverseAddr(ip); err == nil && z.PTR[dns.Fqdn(ptr)] == "" {
				z.PTR[dns.Fqdn(ptr)] = record.Hostname
			}
		}
	}
}

func (z *zoneData) addLease(lease dhcpLeaseEvent, source zoneRecordSource) {
	z.addLeaseWithPriority(lease, source, source)
}

func (z *zoneData) addLeaseWithPriority(lease dhcpLeaseEvent, source, priority zoneRecordSource) {
	if lease.IP == "" || lease.Hostname == "" {
		return
	}
	ttl := uint32(z.DHCP.TTL)
	if ttl == 0 {
		ttl = 60
	}
	ip := net.ParseIP(lease.IP)
	if ip == nil {
		return
	}
	if ip.To4() != nil {
		z.addRecordWithPriority(lease.Hostname, lease.IP, "", ttl, source, priority)
		return
	}
	z.addRecordWithPriority(lease.Hostname, "", lease.IP, ttl, source, priority)
}

func (z *zoneData) addRecoveredLease(record dnsresolver.RuntimeDHCPHostRecord) {
	if record.Hostname == "" || record.IP == "" {
		return
	}
	source := zoneRecordSourceStickySnapshot
	if record.Reserved {
		source = zoneRecordSourceReservation
	}
	z.addLease(dhcpLeaseEvent{IP: record.IP, Hostname: record.Hostname}, source)
}

func (z *zoneData) mergeRecord(record zoneRecord) {
	z.mergeRecordWithPriority(record, record.Source)
}

func (z *zoneData) mergeRecordWithPriority(record zoneRecord, priority zoneRecordSource) {
	if record.Hostname == "" {
		return
	}
	record.Hostname = dns.Fqdn(record.Hostname)
	name := strings.ToLower(record.Hostname)
	conflicts := map[string]zoneRecord{}
	sharedStaticPTR := map[string]bool{}
	if existing, exists := z.Records[name]; exists {
		if existing.Source > priority ||
			(existing.Source == priority && record.Source == zoneRecordSourceStickySnapshot) {
			return
		}
		conflicts[name] = existing
	}
	for _, ip := range append(append([]string(nil), record.IPv4...), record.IPv6...) {
		ptr, err := dns.ReverseAddr(ip)
		if err != nil {
			continue
		}
		target := z.PTR[dns.Fqdn(ptr)]
		if target == "" || strings.EqualFold(target, record.Hostname) {
			continue
		}
		existingName := strings.ToLower(dns.Fqdn(target))
		existing, exists := z.Records[existingName]
		if exists && existing.Source == zoneRecordSourceStatic && record.Source == zoneRecordSourceStatic {
			// Explicit static names may share an address. Keep both forward
			// records, with the first declared static name owning the PTR.
			sharedStaticPTR[dns.Fqdn(ptr)] = true
			continue
		}
		if !exists || existing.Source >= priority {
			return
		}
		conflicts[existingName] = existing
	}
	for conflictName := range conflicts {
		z.removeRecord(conflictName)
	}
	z.Records[name] = record
	for _, ip := range append(append([]string(nil), record.IPv4...), record.IPv6...) {
		if ptr, err := dns.ReverseAddr(ip); err == nil {
			if !sharedStaticPTR[dns.Fqdn(ptr)] {
				z.PTR[dns.Fqdn(ptr)] = record.Hostname
			}
		}
	}
}

func (z *zoneData) removeRecord(name string) {
	record, exists := z.Records[name]
	if !exists {
		return
	}
	delete(z.Records, name)
	for _, ip := range append(append([]string(nil), record.IPv4...), record.IPv6...) {
		ptr, err := dns.ReverseAddr(ip)
		if err != nil {
			continue
		}
		ptrName := dns.Fqdn(ptr)
		if strings.EqualFold(z.PTR[ptrName], record.Hostname) {
			delete(z.PTR, ptrName)
		}
	}
}

func (z *zoneData) deleteDynamic(ip string) {
	for name, record := range z.Records {
		if record.Source >= zoneRecordSourceReservation {
			continue
		}
		if contains(record.IPv4, ip) || contains(record.IPv6, ip) {
			z.removeRecord(name)
		}
	}
}

func (z *zoneData) loadDnsmasqLeases(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		if z.authoritativeLeases {
			return err
		}
		if !os.IsNotExist(err) {
			slog.Warn("optional DNS lease import failed", "error", err)
		}
		return nil
	}
	now := time.Now().Unix()
	for i, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || fields[0] == "duid" {
			continue
		}
		if z.authoritativeLeases {
			expiry, err := strconv.ParseInt(fields[0], 10, 64)
			if err != nil || len(fields) < 4 || net.ParseIP(fields[2]) == nil {
				return fmt.Errorf("invalid dnsmasq lease in %s at line %d", path, i+1)
			}
			if expiry != 0 && expiry <= now {
				continue
			}
		}
		if len(fields) < 4 || fields[3] == "*" {
			continue
		}
		z.addLease(dhcpLeaseEvent{IP: fields[2], Hostname: fields[3]}, zoneRecordSourceActiveLeaseFile)
	}
	return nil
}

func sourceMatches(matches []string, qname string) bool {
	if len(matches) == 0 {
		return true
	}
	name := strings.TrimSuffix(strings.ToLower(qname), ".")
	for _, match := range matches {
		m := strings.TrimSuffix(strings.ToLower(match), ".")
		if m == "" || m == "." || name == m || strings.HasSuffix(name, "."+m) {
			return true
		}
	}
	return false
}

func dnsCacheKey(localAddr string, req *dns.Msg) string {
	if len(req.Question) == 0 {
		return localAddr
	}
	q := req.Question[0]
	return strings.ToLower(localAddr + "|" + q.Name + "|" + dns.TypeToString[q.Qtype])
}

func dnsMessageTTL(msg *dns.Msg, spec api.DNSResolverCacheSpec) time.Duration {
	// Transient failures are not negative answers about a name's existence.
	// In particular, never retain a downstream resolver's SERVFAIL using the
	// configured NXDOMAIN/NODATA lifetime.
	if msg == nil || (msg.Rcode != dns.RcodeSuccess && msg.Rcode != dns.RcodeNameError) {
		return 0
	}
	ttl := uint32(60)
	if len(msg.Answer) > 0 {
		ttl = msg.Answer[0].Header().Ttl
	}
	out := time.Duration(ttl) * time.Second
	if spec.MinTTL != "" {
		if min, err := time.ParseDuration(spec.MinTTL); err == nil && out < min {
			out = min
		}
	}
	if spec.MaxTTL != "" {
		if max, err := time.ParseDuration(spec.MaxTTL); err == nil && out > max {
			out = max
		}
	}
	if len(msg.Answer) == 0 && spec.NegativeTTL != "" {
		if negative, err := time.ParseDuration(spec.NegativeTTL); err == nil {
			out = negative
		}
	}
	return out
}

func refName(ref string) string {
	if i := strings.LastIndex(ref, "/"); i >= 0 {
		return ref[i+1:]
	}
	return ref
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
