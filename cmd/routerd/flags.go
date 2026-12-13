// SPDX-License-Identifier: BSD-3-Clause

package main

import "flag"

type applyFlagValues struct {
	ConfigPath        *string
	StatusFile        *string
	DnsmasqConfigPath *string
	NftablesPath      *string
	StatePath         *string
	Once              *bool
	DryRun            *bool
	AllowMgmtLockout  *bool
}

func registerApplyFlags(fs *flag.FlagSet, includeConfig, includeOnce bool) applyFlagValues {
	var flags applyFlagValues
	if includeConfig {
		flags.ConfigPath = fs.String("config", defaultConfigPath, "config path")
	}
	flags.StatusFile = fs.String("status-file", defaultStatusFile(), "status file")
	flags.DnsmasqConfigPath = fs.String("dnsmasq-file", defaultDnsmasqConfigPath, "routerd-managed dnsmasq config file")
	flags.NftablesPath = fs.String("nftables-file", defaultNftablesPath, "routerd-managed nftables ruleset file")
	flags.StatePath = fs.String("state-file", defaultStatePath, "routerd state database file")
	if includeOnce {
		flags.Once = fs.Bool("once", false, "run one apply loop")
	}
	flags.DryRun = fs.Bool("dry-run", false, "plan without applying changes")
	flags.AllowMgmtLockout = fs.Bool("allow-mgmt-lockout", false, "allow apply to continue despite ManagementAccess lockout findings")
	return flags
}

func (flags applyFlagValues) applyOptions(fs *flag.FlagSet, configPath string) applyOptions {
	statusFile := *flags.StatusFile
	if *flags.DryRun {
		statusFile = ""
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "status-file" {
				statusFile = *flags.StatusFile
			}
		})
	}
	return applyOptions{
		ConfigPath:          configPath,
		StatusFile:          statusFile,
		DnsmasqConfigPath:   *flags.DnsmasqConfigPath,
		NftablesPath:        *flags.NftablesPath,
		StatePath:           *flags.StatePath,
		DryRun:              *flags.DryRun,
		AllowMgmtLockout:    *flags.AllowMgmtLockout,
		AnnounceDryRunToCLI: true,
	}
}
