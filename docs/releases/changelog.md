---
title: Changelog
---

# Changelog

routerd release history. The format follows [Keep a Changelog](https://keepachangelog.com/).
Changes are grouped under Added, Changed, Deprecated, Removed, Fixed, and Security.
Versions, however, do not follow Semantic Versioning; routerd uses date-and-time-based
release versions in `vYYYYMMDD.HHmm` format.
The software is at the v1alpha1 stage; releases may contain breaking changes.

## Unreleased

## v20270102.1014

### Added

- DHCPv4Server now accepts disjoint `spec.additionalRanges` on a single LAN. Additional ranges inherit the main pool’s lease time and options without allocating the gaps.

## v20261230.1609

- Restore SSH login keys for ubuntu from `spec.sshAuthorizedKeys` on Live ISO boots.

## v20261226.0244

- **Breaking:** A configuration with a field that its type does not define now fails to load. This covers the Router and every level of each resource's `metadata` and `spec`. Such fields were silently ignored, which hid leftover old fields and misspelled names. `routerd validate` fails on such a configuration and routerd does not start, so check it with the new version's `routerd validate` before upgrading. `routerd rollback` also cannot restore a saved generation that contains such a field. A YAML alias can only refer to an anchor defined in the same `spec`.
- **Breaking:** Remove `MobilityPool` `ownershipDiscovery.allowEmptyAfter`. A configuration that still contains it fails to load.
- An on-prem `MobilityPool` whose segment has no detected client is no longer shown as `Pending`. The pool is `Ready`, and detection is reported separately as `discoveryPhase: NoClients` with a reason. `Pending` now means that the client observers are not active, are starting, or that a detected client is not resolved as locally owned. `discoveryLastObservedAt` replaces `discoveryCompletedAt`, and `discoveryFreshUntil` is removed for on-prem discovery.

## v20261225.0727

- When the DHCPv6-PD client starts from a saved, still valid lease, routerd now reads its state immediately. The status reader did not subscribe to the daemon ready event, so after a VRRP takeover the delegation could stay `Pending` for several seconds until the next periodic read.

## v20261224.1748

- A Debian package upgrade no longer stops routerd and its helper services before unpacking. After the files are replaced, routerd restarts first, then each helper that still runs a replaced binary restarts one at a time. Downgrades and removal still stop everything first. The upgrade to this version still runs the previous package's stop script, so the shorter interruption starts with the next upgrade.
- Controllers that react to the same resource change now run independently instead of one at a time. After a VRRP takeover, publishing the VIP no longer waits for unrelated work such as DHCP lease sync over SSH to the peer.
- When a resource's `when` condition turns false, its status is now recorded once by a single writer instead of by every controller. During a VRRP takeover, the old primary no longer rewrites the same status many times over.
- When the VRRP controller finds keepalived stopped and restarts it, it now withdraws the deferred VIP in that pass instead of reading the stale MASTER role again. keepalived cuts off its stop notification after one second, so the VIP could otherwise be put back on a node that is no longer MASTER.
- Removed the fallback that cleaned up static VirtualAddress entries left by routerd versions older than 2026-07-31. Versions since then have already done that one-time cleanup.

## v20261223.0113

- **Breaking:** Remove `RouterdCluster` and `VXLANTunnel.spec.when`. A configuration that still contains either one fails to load. Regular VXLAN, VRRP and VIPs, DHCP lease sync, NAT44 session sync, and SAM remain unchanged. (#1435)
- **Breaking:** Remove `FirewallRule.spec.port`; use `spec.destinationPorts`. The old field fails to load so that a port condition is never dropped silently. (#1457)
- **Breaking:** Remove the `outboundInterface` / `sourceCIDRs` / `translation` form of `NAT44Rule`; use `type`, `egressInterface` or `egressPolicyRef`, and `sourceRanges`. The old form fails validation. (#1457)
- **Breaking:** Remove `routeTable` and `metric` from `EgressRoutePolicy` candidates and targets; use `table` and `routeMetric`. A leftover `routeTable` fails validation. A leftover `metric` passes `routerd validate` but is ignored, and the route falls back to metric 50. (#1457)
- Remove `ManagementAccess.spec.allowSourceCIDRs` and `FirewallPolicy.spec.sameRoleAccept`, which never affected runtime behavior. Leftover values are ignored. (#1457)
- `plan`, `check`, and dry-run no longer start the apply controllers. `check` and dry-run validate generated dnsmasq configuration in a temporary directory, and dry-run writes a result file only when `--status-file` is given. (#1434)
- Flow logging no longer collects unused conntrack statistics or converts the same entries twice. End-of-flow detection still uses every observed key. (#1452)
- Reuse shared code for DHCPv4 and PPPoE status, event matching, CLI kind aliases, dnsmasq hosts generation, and NAT44 sync preparation. Configuration and CLI aliases remain unchanged. (#1456)

## v20261203.0144

- Prepare the proxy ARP source address before installing FIB routes, so that SAM converges on first start without a manually configured address. (#1433)

## v20261201.0619

- Remove configuration fields that never affected runtime behavior, ignored command-line flags, and the disconnected DHCPv6 callback endpoint. Existing DHCP DNS advertisement, DNS lease records, PD clients, and active control APIs remain unchanged.
- Simplify BGP, event delivery, daemon clients, controllers, renderers, and status output by removing unread state, unused override points, duplicate validation, and test-only entry points.
- Keep published schema URLs while generating the website copies from the canonical files in `schemas/` instead of tracking a second identical set.
- Remove duplicate SAM/FIB checks after typed validation, unused immutable SQLite reads and daemon metadata, test-only history tuning, and remaining unused helpers and wrappers. Keep cross-pool overlap rejection, live WAL reads, BGP unit paths, and the fixed 20-entry error history.
- Remove remaining unused log-store prune entry points, getters, resource-reference adapters, and test-only compatibility wrappers. Keep transactional retention, DHCPv6 retry and PD expiry, and SAM/FIB policy behavior unchanged.
- Simplify DNS resolver service-unit generation and HybridRoute reconciliation by removing unused configuration normalization and context arguments. Runtime validation, daemon reload normalization, hybrid status calculation, and `--once` behavior remain unchanged.

## v20261130.0108

- Remove unused legacy reload and database APIs, unreachable state-copy and callback branches, leftover helpers, tests that did not verify their stated purpose, empty test files, and unused CI outputs. Keep the active reload, backup, TrafficFlow synchronization, OS-specific snapshot, and documentation path-exclusion paths.

## v20261127.1753

- Remove the unused scheduled-apply option, duplicate DNS resolver and RA observer side state/event histories, the DHCP relay direct socket/API path, the legacy in-process healthcheck runner, and the separate and built-in DPI classifiers. Keep daemon live status, durable DHCP callback recovery, standalone healthcheck units, and direct ndpi-agent classification.

## v20261127.1548

- The DNS resolver treats unexpected listener exits and failures to send responses as errors, records events outside the cache lock, and logs upstream healthy or down events only when the state changes.

## v20261126.1233

- DNS keeps configured DHCP reservation names and reverse records after lease removal.

## v20261119.1122

- Cached DNS answers return the remaining TTL. BGP reads local IPv4 addresses in one dump. Traffic history keeps active connections open even outside the detail sample. The main Debian package uses xz compression.

## v20261118.1332

- Honor dynamic BGP peer conditions, resolve resource kinds and log paths consistently, and open live state read-only for diagnostics. Simplify event history, scheduled observation and package builds. Build the Web Console with esbuild.

## v20261117.0407

- Unify main-unit ownership in the Debian package; replace client process supervision with service-manager operations, fix generated capabilities, start the DHCP fingerprint watcher with dnsmasq, and group routerd services in `routerd.slice`. Remove `render systemd-service`; main-daemon Telemetry updates require a restart. Preserve drop-ins and persistent data on removal.

## v20261117.0008

- Fix Debian package upgrades and reinstalls failing when systemd retains a non-existent routerd helper unit.

## v20261116.2323

- Unify Linux installation and upgrades on Debian packages, preserving existing configuration and managing service shutdown and startup through package installation.

## v20261115.1721

- Remove the browser configuration wizard and publish plain Markdown documentation with YAML definitions for every resource kind.

## v20261114.0631

### Fixed

- Treat an empty IPv4 address list as an unconfigured IPIP interface so first-boot reconciliation can assign its addresses.
- Use the existing casper `noprompt` option for appliance Live ISO reboots; do not require an interactive media-removal confirmation.

## v20261114.0607

### Changed

- Simplify typed configuration access, SQLite-backed controller stores, status transitions, event consumers, MTU selection, SAM input decoding, and Linux IPIP observation. Remove unused compatibility paths and redundant test-only code.
- Keep PD lease data in one authoritative object status and define its stored fields once, preserving lease identities, deadlines, and previous prefixes.

### Fixed

- Restore the matching applied configuration generation after daemon restart.
- Stop pending EventRule timers when configuration changes remove their controller generation, and remove stale object statuses after successful configuration persistence.

[Release history](https://github.com/imksoo/routerd/releases)
