// SPDX-License-Identifier: BSD-3-Clause

package render

import (
	"strings"
	"testing"

	"github.com/imksoo/routerd/pkg/api"
	"github.com/imksoo/routerd/pkg/logstore"
)

func TestDnsmasqStickyHostLinesKeepsIPv6(t *testing.T) {
	hosts := []logstore.DHCPStickyLease{{MAC: "02:00:00:00:01:50", IP: "2001:db8::150", Family: "ipv6"}}
	if got := DnsmasqStickyHostLines(hosts, []api.DHCPv4ReservationSpec{{MACAddress: "02:00:00:00:01:50", IPAddress: "192.0.2.150"}}, true, true); len(got) != 1 {
		t.Fatalf("IPv6 sticky host count = %d, want 1", len(got))
	}
}

func TestDnsmasqConfigExcludesDNSResolverSources(t *testing.T) {
	router := &api.Router{
		Spec: api.RouterSpec{Resources: []api.Resource{
			{
				TypeMeta: api.TypeMeta{APIVersion: api.NetAPIVersion, Kind: "Interface"},
				Metadata: api.ObjectMeta{Name: "lan"},
				Spec:     api.InterfaceSpec{IfName: "ens19", Managed: true},
			},
			{
				TypeMeta: api.TypeMeta{APIVersion: api.NetAPIVersion, Kind: "IPv4StaticAddress"},
				Metadata: api.ObjectMeta{Name: "lan-ipv4"},
				Spec:     api.IPv4StaticAddressSpec{Interface: "lan", Address: "192.168.10.3/24"},
			},
			{
				TypeMeta: api.TypeMeta{APIVersion: api.NetAPIVersion, Kind: "DHCPv4Server"},
				Metadata: api.ObjectMeta{Name: "dhcpv4"},
				Spec:     api.DHCPv4ServerSpec{Server: "dnsmasq", Managed: true, ListenInterfaces: []string{"lan"}},
			},
			{
				TypeMeta: api.TypeMeta{APIVersion: api.NetAPIVersion, Kind: "DHCPv4Server"},
				Metadata: api.ObjectMeta{Name: "lan-dhcpv4"},
				Spec: api.DHCPv4ServerSpec{

					Interface:    "lan",
					RangeStart:   "192.168.10.130",
					RangeEnd:     "192.168.10.139",
					RouterSource: "interfaceAddress",
					DNSSource:    "self",
				},
			},
			{
				TypeMeta: api.TypeMeta{APIVersion: api.NetAPIVersion, Kind: "DNSResolver"},
				Metadata: api.ObjectMeta{Name: "lan-resolver"},
				Spec: api.DNSResolverSpec{
					Listen:  []api.DNSResolverListenSpec{{Addresses: []string{"127.0.0.1"}, Port: 53}},
					Sources: []api.DNSResolverSourceSpec{{Kind: "upstream", Match: []string{"."}, Upstreams: []string{"https://cloudflare-dns.com/dns-query"}}},
				},
			},
		}},
	}
	data, _, err := DnsmasqConfig(router, DnsmasqRuntime{})
	if err != nil {
		t.Fatalf("render dnsmasq: %v", err)
	}
	if got := string(data); strings.Contains(got, "server=") || strings.Contains(got, "listen-address=") {
		t.Fatalf("dnsmasq must not render DNS resolver sources:\n%s", got)
	}
}
