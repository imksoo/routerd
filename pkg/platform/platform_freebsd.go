// SPDX-License-Identifier: BSD-3-Clause

//go:build freebsd

package platform

// FreeBSD support is in-progress. These defaults describe the install
// layout so packaging, rc.d scripts, renderers, and the limited FreeBSD
// applier can target stable paths. See docs/platforms.md.

func currentDefaults() Defaults {
	return Defaults{
		OS:                OSFreeBSD,
		SysconfDir:        "/usr/local/etc/routerd",
		RuntimeDir:        "/var/run/routerd",
		StateDir:          "/var/db/routerd",
		DnsmasqConfigFile: "/usr/local/etc/routerd/dnsmasq.conf",
	}
}

func currentFeatures() Features {
	return Features{
		HasPF:       true,
		HasIproute2: false,
		HasRCD:      true,
	}
}
