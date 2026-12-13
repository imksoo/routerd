// SPDX-License-Identifier: BSD-3-Clause

package controlapi

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/imksoo/routerd/pkg/bus"
	"github.com/imksoo/routerd/pkg/daemonapi"
)

const reconcileErrorHistoryLimit = 20

type ControllerRuntimeStore struct {
	Bus         *bus.Bus
	mu          sync.RWMutex
	controllers map[string]ControllerStatus
}

func (s *ControllerRuntimeStore) Snapshot() []ControllerStatus {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]ControllerStatus, 0, len(s.controllers))
	for _, controller := range s.controllers {
		if len(controller.ReconcileErrorHistory) > 0 {
			controller.ReconcileErrorHistory = append([]ReconcileErrorEntry(nil), controller.ReconcileErrorHistory...)
		}
		out = append(out, controller)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (s *ControllerRuntimeStore) ControllerStarted(ctx context.Context, name string, interval time.Duration) {
	if s == nil || name == "" {
		return
	}
	s.mu.Lock()
	controller := s.controllerLocked(name)
	first := controller.Mode != "live"
	controller.Interval = interval.String()
	if first {
		controller.Mode = "live"
		controller.Reason = ControllerModeReasonLive
		controller.Message = "controller is reconciling declared router state"
		controller.ResourceKinds = controllerResourceKinds(name)
	}
	s.controllers[name] = controller
	s.mu.Unlock()

	if first && s.Bus != nil {
		event := daemonapi.NewEvent(daemonapi.DaemonRef{Name: "routerd", Kind: "routerd", Instance: "controller"}, "routerd.controller.mode.changed", daemonapi.SeverityInfo)
		event.Attributes = map[string]string{
			"controller":    name,
			"mode":          controller.Mode,
			"previousMode":  "unknown",
			"reason":        string(controller.Reason),
			"message":       controller.Message,
			"resourceKinds": strings.Join(controller.ResourceKinds, ","),
		}
		_ = s.Bus.Publish(ctx, event)
	}
}

func controllerResourceKinds(name string) []string {
	switch name {
	case "log-retention":
		return []string{"LogRetention"}
	case "ipv4-static-address":
		return []string{"IPv4StaticAddress"}
	case "lan-address":
		return []string{"IPv6DelegatedAddress"}
	case "dhcpv4-lease":
		return []string{"DHCPv4Client"}
	case "dhcpv6-server":
		return []string{"DHCPv4Server", "DHCPv4Reservation", "DHCPv4Relay", "DHCPv6Server", "IPv6RouterAdvertisement"}
	case "dhcp-lease-sync":
		return []string{"DHCPv4ServerLeaseSync", "DHCPv6ServerLeaseSync", "DHCPv6PrefixDelegationLeaseSync"}
	case "nat44-session-sync":
		return []string{"NAT44SessionSync"}
	case "dns-resolver":
		return []string{"DNSResolver", "DNSForwarder", "DNSUpstream", "DNSZone"}
	case "dslite":
		return []string{"DSLiteTunnel"}
	case "firewall":
		return []string{"FirewallZone", "FirewallPolicy", "FirewallRule", "FirewallFlowPinhole", "ClientPolicy", "PortForward", "IngressService", "IPAddressSet", "LocalServiceRedirect"}
	case "ingress-service":
		return []string{"IngressService"}
	case "bgp":
		return []string{"BGPRouter", "BGPPeer", "BFD"}
	case "bfd":
		return []string{"BFD"}
	case "vrrp":
		return []string{"VirtualAddress"}
	case "nat44":
		return []string{"NAT44Rule", "NAT44FlowDNATPinhole", "PortForward", "IngressService", "IPAddressSet", "LocalServiceRedirect"}
	case "network-adoption":
		return []string{"NetworkAdoption", "IPv6RAAddress"}
	case "package":
		return []string{"Package"}
	case "kernel-module":
		return []string{"KernelModule"}
	case "pppoe-session":
		return []string{"PPPoESession"}
	case "ipv4-route":
		return []string{"IPv4Route", "IPv4StaticRoute"}
	case "hybrid-route":
		return []string{"ClusterNetworkRoute"}
	case "egress-route-policy":
		return []string{"EgressRoutePolicy"}
	case "service-unit":
		return []string{"ServiceUnit", "TailscaleNode", "HealthCheck", "FirewallEventLog", "TrafficFlowLog", "DHCPv4Client", "DHCPv6PrefixDelegation", "PPPoESession", "IPv6RouterAdvertisement"}
	default:
		return nil
	}
}

func (s *ControllerRuntimeStore) ControllerReconciled(name, trigger, resourceKind, resourceName string, interval, duration time.Duration, err error) {
	if s == nil || name == "" {
		return
	}
	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	controller := s.controllerLocked(name)
	controller.Interval = interval.String()
	controller.LastTrigger = trigger
	controller.LastReconcileTime = ptrTime(now)
	controller.NextReconcileTime = ptrTime(now.Add(interval))
	controller.ReconcileCount++
	controller.LastDuration = duration.String()
	controller.LastDurationMillis = durationMillis(duration)
	if duration > durationFromMillis(controller.MaxDurationMillis) {
		controller.MaxDuration = duration.String()
		controller.MaxDurationMillis = durationMillis(duration)
		controller.MaxDurationAt = ptrTime(now)
	}
	previousTotal := controller.AverageDurationMillis * float64(controller.ReconcileCount-1)
	controller.AverageDurationMillis = (previousTotal + durationMillis(duration)) / float64(controller.ReconcileCount)
	controller.AverageDuration = durationFromMillis(controller.AverageDurationMillis).String()
	if err != nil {
		controller.ReconcileErrorCount++
		controller.ConsecutiveErrorCount++
		controller.CurrentError = true
		controller.LastError = err.Error()
		controller.LastErrorTime = ptrTime(now)
		entry := ReconcileErrorEntry{
			StartedAt:    now.Add(-duration),
			CompletedAt:  now,
			Duration:     duration.String(),
			DurationMs:   durationMillis(duration),
			Trigger:      trigger,
			ResourceKind: resourceKind,
			ResourceName: resourceName,
			Error:        err.Error(),
		}
		controller.ReconcileErrorHistory = appendReconcileErrorEntry(controller.ReconcileErrorHistory, entry)
	} else {
		if controller.CurrentError || controller.ConsecutiveErrorCount > 0 || controller.LastError != "" {
			controller.LastErrorClearedAt = ptrTime(now)
		}
		controller.ConsecutiveErrorCount = 0
		controller.CurrentError = false
		controller.LastError = ""
		controller.LastSuccessTime = ptrTime(now)
	}
	s.controllers[name] = controller
}

func appendReconcileErrorEntry(history []ReconcileErrorEntry, entry ReconcileErrorEntry) []ReconcileErrorEntry {
	history = append(history, entry)
	if len(history) > reconcileErrorHistoryLimit {
		// drop oldest entries first
		excess := len(history) - reconcileErrorHistoryLimit
		history = append([]ReconcileErrorEntry(nil), history[excess:]...)
	}
	return history
}

func (s *ControllerRuntimeStore) controllerLocked(name string) ControllerStatus {
	if s.controllers == nil {
		s.controllers = map[string]ControllerStatus{}
	}
	controller := s.controllers[name]
	if controller.Name == "" {
		controller.Name = name
		controller.Mode = "unknown"
		controller.Reason = ControllerModeReasonUnknown
	}
	return controller
}

func durationMillis(duration time.Duration) float64 {
	return float64(duration) / float64(time.Millisecond)
}

func durationFromMillis(value float64) time.Duration {
	return time.Duration(value * float64(time.Millisecond))
}

func ptrTime(value time.Time) *time.Time {
	return &value
}
