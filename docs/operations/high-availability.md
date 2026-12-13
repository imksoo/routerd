# High availability

`RouterdCluster` gates renderer and applier work with a lightweight file-based
lease. It is intentionally separate from VIP ownership: keepalived or CARP still
decides which router owns a VIP, while routerd uses the lease to decide which
node may mutate host configuration.

The leader locks `spec.leasePath` and renews the lease before `spec.leaseTTL`
expires. Each controller generation checks the lease again. If routerd cannot
record the decision, it releases any acquired lock and stops preparing that
generation.

On standby, `serve` continues observing local state. It checks dnsmasq in a
temporary directory and leaves the live firewall, NAT and path MTU files alone.
It skips SSH host key updates, log retention, SAM enrollment, mobility changes
and provider actions. The service controller still stops routerd-managed local
clients, including DHCP, PPPoE and the RA and ARP observers. On promotion the
new generation resumes normal reconciliation.

Standby nodes suppress DHCP events to DNS resolvers. Each leader generation
reloads the affected resolvers once even when their configuration is unchanged.
Synchronize `DNSZone.spec.dhcpDerived.leaseFile` before promotion. If omitted,
zones with `sources` use the local DHCP server's lease file when available.
A failed read preserves the running zone and sets `reloadPending` for retry.
Check forward and PTR answers after adding and removing a dynamic lease on
a client without a reservation or sticky hold.

On standby, one-shot `apply` builds the plan, records cluster status and skips
host changes. NAT44 event stream workers run only under continuous `serve`.

Example:

```yaml
apiVersion: system.routerd.net/v1alpha1
kind: RouterdCluster
metadata:
  name: edge-ha
spec:
  peers:
    - routerd-01.lain.local
    - routerd-02.lain.local
  leaseTTL: 30s
  leasePath: /var/lib/routerd/ha-lease
```

Use a local path when only one routerd process can run on the host. Use a shared
filesystem path when multiple hosts must elect one applier. The filesystem must
provide working advisory locks; otherwise use this resource only for status and
keep the actual apply service enabled on one node.

Status fields:

| Field | Meaning |
| --- | --- |
| `phase` | `Leader` or `Standby` |
| `identity` | Local routerd identity, defaulting to hostname |
| `holder` | Current lease holder |
| `expiresAt` | Lease expiry timestamp |
| `leasePath` | Lease file path |

See `examples/ha-2-node.yaml` for a minimal two-node shape.
