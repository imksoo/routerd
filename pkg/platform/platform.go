// SPDX-License-Identifier: BSD-3-Clause

package platform

import (
	"path/filepath"
	"strings"
)

// OS identifies the host operating system family routerd is running on.
type OS string

const (
	OSLinux   OS = "linux"
	OSFreeBSD OS = "freebsd"
	OSOther   OS = "other"
)

// Defaults groups OS-specific filesystem locations used by routerd.
//
// Path values are intentionally absolute so they can be embedded in
// generated systemd units, rc.d scripts, packaging
// manifests, and command-line flag defaults.
type Defaults struct {
	OS OS

	// SysconfDir holds router.yaml and rendered configuration.
	SysconfDir string
	// RuntimeDir holds runtime sockets, status files, and pid files.
	RuntimeDir string
	// StateDir holds persistent state.
	StateDir string
	// NetworkdDropinDir is the systemd-networkd drop-in directory.
	// Empty on platforms without systemd-networkd.
	NetworkdDropinDir string
	// SystemdSystemDir is the directory for routerd-managed systemd
	// service units. Empty on platforms without systemd.
	SystemdSystemDir string
	// TimesyncdDropinFile is the timesyncd drop-in routerd manages.
	// Empty on platforms without systemd-timesyncd.
	TimesyncdDropinFile string

	// DnsmasqConfigFile is the routerd-managed dnsmasq config.
	DnsmasqConfigFile string
	// NftablesFile is the routerd-managed nftables ruleset path.
	// Empty on platforms without nftables.
	NftablesFile string
}

// Features describes which host integrations the current platform
// supports. Renderers and appliers consult these flags rather than
// inspecting runtime.GOOS directly.
type Features struct {
	// HasSystemd indicates that systemctl is the service manager.
	HasSystemd bool
	// HasSystemdTimesyncd indicates the host uses systemd-timesyncd.
	HasSystemdTimesyncd bool
	// HasPF indicates the BSD pf packet filter is available.
	HasPF bool
	// HasIproute2 indicates the iproute2 toolchain (ip, ss, etc.).
	HasIproute2 bool
	// HasRCD indicates the FreeBSD rc.d service framework.
	HasRCD bool
}

// Current returns the defaults and features for the OS this binary was
// built for. It is selected at compile time via build tags so the
// compiler can drop unused branches.
func Current() (Defaults, Features) {
	return currentDefaults(), currentFeatures()
}

// CurrentOS returns the OS identifier for the build.
func CurrentOS() OS {
	return currentDefaults().OS
}

// StatusFile returns the default status file path.
func (d Defaults) StatusFile() string {
	return d.RuntimeDir + "/status.json"
}

// SocketFile returns the default control-API Unix socket path.
func (d Defaults) SocketFile() string {
	return d.RuntimeDir + "/routerd.sock"
}

// StatusSocketFile returns the default read-only status Unix socket path.
func (d Defaults) StatusSocketFile() string {
	return d.RuntimeDir + "/routerd-status.sock"
}

// DBFile returns the default structured state database path.
func (d Defaults) DBFile() string {
	return d.StateDir + "/routerd.db"
}

// FirewallLogFile returns the default firewall event log database path.
func (d Defaults) FirewallLogFile() string {
	return strings.TrimRight(d.StateDir, "/") + "/firewall-logs.db"
}

// ManagedDnsmasqConfigFile returns the config used by apply and the controller.
func (d Defaults) ManagedDnsmasqConfigFile() string {
	if d.OS == OSLinux {
		return strings.TrimRight(d.RuntimeDir, "/") + "/dnsmasq.conf"
	}
	return d.DnsmasqConfigFile
}

// ManagedNftablesFile returns the NAT artifact shared by apply and serve.
func (d Defaults) ManagedNftablesFile() string {
	if d.OS == OSLinux {
		return strings.TrimRight(d.RuntimeDir, "/") + "/nat44.nft"
	}
	return d.NftablesFile
}

// DnsmasqLeaseFile returns the default managed dnsmasq lease file path.
func (d Defaults) DnsmasqLeaseFile() string {
	return strings.TrimRight(d.StateDir, "/") + "/dnsmasq/dnsmasq.leases"
}

// DnsmasqLeaseCandidates returns the dnsmasq lease paths readers should try.
func DnsmasqLeaseCandidates(d Defaults) []string {
	return []string{d.DnsmasqLeaseFile(), "/var/lib/misc/dnsmasq.leases"}
}

// BGPPaths returns the sockets and durable applied-state file shared by the
// CLI, controller, and managed daemon.
func (d Defaults) BGPPaths() (socket, controlSocket, state string) {
	return filepath.Join(d.RuntimeDir, "bgp", "gobgp.sock"),
		filepath.Join(d.RuntimeDir, "bgp", "control.sock"),
		filepath.Join(d.StateDir, "bgp", "applied.json")
}

// ConfigFile returns the default router.yaml path.
func (d Defaults) ConfigFile() string {
	return d.SysconfDir + "/router.yaml"
}

// DHCPEventQueueFile is persistent and independent of control sockets and configuration paths.
func (d Defaults) DHCPEventQueueFile() string {
	return filepath.Join(d.StateDir, "dhcp-events", "pending.db")
}
