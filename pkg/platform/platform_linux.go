// SPDX-License-Identifier: BSD-3-Clause

//go:build linux

package platform

func currentDefaults() Defaults {
	return Defaults{
		OS:                  OSLinux,
		SysconfDir:          "/usr/local/etc/routerd",
		RuntimeDir:          "/run/routerd",
		StateDir:            "/var/lib/routerd",
		NetworkdDropinDir:   "/etc/systemd/network",
		SystemdSystemDir:    "/etc/systemd/system",
		TimesyncdDropinFile: "/etc/systemd/timesyncd.conf.d/routerd.conf",
		DnsmasqConfigFile:   "/usr/local/etc/routerd/dnsmasq.conf",
		NftablesFile:        "/usr/local/etc/routerd/nftables.nft",
	}
}

func currentFeatures() Features {
	return Features{
		HasSystemd:          true,
		HasSystemdTimesyncd: true,
		HasIproute2:         true,
	}
}
