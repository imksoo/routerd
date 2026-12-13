# High availability

`RouterdCluster` 通过轻量的文件式租约，控制生成器与应用处理的行为，与 VIP 的拥有权相互独立。VIP 由哪台路由器持有由 keepalived 或 CARP 决定，routerd 则通过租约决定哪个节点可以变更主机配置。

领导节点持有 `spec.leasePath` 的排他锁，并在 `spec.leaseTTL` 到期前续租。每一代控制器都会重新判断租约状态。如果无法保存判断结果，routerd 会释放已取得的锁并中止该代控制器的启动。

在待机节点上，`serve` 继续观测本地状态。它在临时目录中检查 dnsmasq，保留现用的防火墙、NAT 和路径 MTU 配置文件。待机节点跳过 SSH 主机密钥更新、日志清理、SAM 注册、移动性变更和提供商操作。服务控制器仍会停止由 routerd 管理的本地 DHCP 和 PPPoE 客户端以及 RA 和 ARP 观测器。节点升为领导节点后，新一代控制器恢复正常应用配置。

待机节点不向 DNS 解析器转发 DHCP 事件。每一代领导节点都会让相关解析器重新读取一次租约，即使配置未变。切换前请同步 `DNSZone.spec.dhcpDerived.leaseFile`。省略此项时，设有 `sources` 的区域使用本机 DHCP 服务器的租约文件（如有）。读取失败时保留运行中的区域，并设置 `reloadPending` 以便重试。请用没有固定保留或 Sticky 保留的客户端验证动态租约新增和删除后的正向解析与 PTR。

待机节点上的单次 `apply` 会生成计划并记录集群状态，跳过主机配置变更。NAT44 事件流同步仅在常驻的 `serve` 中运行。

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

若要在同一主机上只保留一个 routerd 进程，本地路径即已足够。
若要在多台主机间选出单一应用进程，请使用 advisory lock 能正确运作的共用文件系统路径。

最小配置示例请参阅 `examples/ha-2-node.yaml`。
