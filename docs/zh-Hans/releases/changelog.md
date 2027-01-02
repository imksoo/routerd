---
title: 变更记录
---

# 变更记录

routerd 的版本历程。格式遵循 [Keep a Changelog](https://keepachangelog.com/zh-CN/)。
变更分类为“新增”“变更”“弃用”“移除”“修复”“安全”。
但版本号不采用 Semantic Versioning，而是使用日期和时间型的 `vYYYYMMDD.HHmm` 格式。
本软件仍处于 v1alpha1 阶段，版本之间可能含有破坏性改动。

## Unreleased

## v20270102.1014

### 新增

- DHCPv4Server 新增 `spec.additionalRanges`，可在同一 LAN 上指定不连续的范围，沿用主池的租期和选项，不分配间隔中的地址。

## v20261230.1609

- Live ISO 启动时从 `spec.sshAuthorizedKeys` 恢复 ubuntu 的 SSH 登录公钥。

## v20261226.0244

- **不兼容变更：** 加载配置时，类型中未定义的字段现在会报错。范围包括 Router 以及各资源 `metadata`、`spec` 的所有层级。以前这些字段会被静默忽略，因此难以发现残留的旧字段和拼写错误。对于这样的配置，`routerd validate` 会失败，routerd 也不会启动。升级前请用新版本的 `routerd validate` 检查。如果已保存的世代含有此类字段，`routerd rollback` 也无法恢复到该世代。YAML 别名只能引用在同一个 `spec` 内定义的锚点。
- **不兼容变更：** 删除 `MobilityPool` 的 `ownershipDiscovery.allowEmptyAfter`。仍保留该字段的配置会加载失败。
- 本地 `MobilityPool` 的网段仅仅没有检测到客户端时，不再显示为 `Pending`。地址池为 `Ready`，检测情况通过 `discoveryPhase: NoClients` 和原因单独显示。`Pending` 现在表示客户端观察器未运行、正在启动，或检测到的客户端尚未判定为本机所有。本地发现以 `discoveryLastObservedAt` 取代 `discoveryCompletedAt`，并删除 `discoveryFreshUntil`。

## v20261225.0727

- DHCPv6-PD 客户端以已保存且仍有效的租约启动时，routerd 现在会立即读取其状态。此前读取状态的控制器没有订阅守护进程就绪事件，VRRP 接管后委派可能保持 `Pending` 数秒，直到下一次定期读取。

## v20261224.1748

- 更新 Debian 软件包时，不再在解包前停止 routerd 及其辅助服务。替换文件后先重启 routerd，再逐个重启仍在运行旧二进制文件的辅助服务。降级和删除时仍会先停止所有服务。更新到本版本时仍会执行上一版软件包的停止脚本，因此从下一次更新起中断才会缩短。
- 响应同一资源变化的控制器现在各自独立运行，不再逐个排队。VRRP 接管后，发布 VIP 时不再等待无关的处理完成，例如通过 SSH 向对端同步 DHCP 租约。
- 资源的 `when` 条件变为假时，其状态现在只由一处写入，而不是由每个控制器写入。VRRP 接管时，原主机不再多次重写相同的状态。
- VRRP 控制器发现 keepalived 已停止并将其重启时，不再重新读取过期的 MASTER 角色，而是在本轮处理中撤下延迟发布的 VIP。keepalived 会在一秒后中断停止时的通知，因此 VIP 可能会重新加到已不是 MASTER 的节点上。
- 删除了清理 2026-07-31 之前版本遗留的静态 VirtualAddress 状态的兼容处理。此后的版本已完成这项一次性清理。

## v20261223.0113

- **不兼容变更：** 删除 `RouterdCluster` 和 `VXLANTunnel.spec.when`。配置中仍保留任一项时将无法加载。普通 VXLAN、VRRP 与 VIP、DHCP 租约同步、NAT44 同步和 SAM 保持不变。(#1435)
- **不兼容变更：** 删除 `FirewallRule.spec.port`，请改用 `spec.destinationPorts`。为避免端口条件被静默丢弃，旧字段会导致加载错误。(#1457)
- **不兼容变更：** 删除 `NAT44Rule` 的 `outboundInterface`、`sourceCIDRs`、`translation` 形式，请使用 `type`、`egressInterface` 或 `egressPolicyRef`，以及 `sourceRanges`。旧形式无法通过验证。(#1457)
- **不兼容变更：** 从 `EgressRoutePolicy` 的候选和目标中删除 `routeTable` 和 `metric`，请使用 `table` 和 `routeMetric`。残留的 `routeTable` 会导致验证错误。残留的 `metric` 能通过 `routerd validate`，但会被忽略，路由度量值将变为 50。(#1457)
- 删除从未影响运行时行为的 `ManagementAccess.spec.allowSourceCIDRs` 和 `FirewallPolicy.spec.sameRoleAccept`。残留值会被忽略。(#1457)
- `plan`、`check` 和 dry-run 不再启动应用控制器。`check` 和 dry-run 在临时目录中检查生成的 dnsmasq 配置；仅在指定 `--status-file` 时，dry-run 才写入结果文件。(#1434)
- 流量记录不再获取未使用的 conntrack 统计，也不再重复转换相同明细。连接结束的判断仍使用全部键。(#1452)
- 将 DHCPv4 与 PPPoE 状态获取、事件匹配、CLI Kind 别名、dnsmasq hosts 生成和 NAT44 同步准备合并为公共处理。配置和 CLI 别名保持不变。(#1456)

## v20261203.0144

- 在写入 FIB 路由前准备 proxy ARP 的源地址，使 SAM 首次启动时无需手动配置地址即可收敛。(#1433)

## v20261201.0619

- 移除不会影响运行时行为的配置项、被忽略的命令行参数和未连接的 DHCPv6 callback endpoint。保留 DHCP 通告的 DNS、租约派生 DNS 记录、PD 客户端和现行 control API。
- 从 BGP、事件投递、守护进程客户端、controller、renderer 和状态输出中移除未读状态、未使用覆盖入口、重复验证和测试专用入口。
- 保持公开 schema URL 不变，同时不再提交第二份相同副本，改为从 `schemas/` 正本生成网站发布文件。
- 移除类型化验证后重复的 SAM/FIB 检查、未使用的 SQLite immutable 读取和守护进程元数据、测试专用的历史上限调整，以及残留的未使用 helper 与 wrapper。保留跨 pool 重叠拒绝、live WAL 读取、BGP unit 路径和固定 20 条错误历史。
- 移除残留的未使用日志 prune 入口、getter、资源引用 adapter 与测试专用兼容 wrapper。保持事务内保留期处理、DHCPv6 重试与 PD 到期处理，以及 SAM/FIB 策略行为不变。
- 移除 DNS 解析器 service unit 生成和 HybridRoute reconcile 中未使用的配置规范化及 context 参数。保留运行时验证、daemon 重载时的规范化、HybridRoute 状态计算和 `--once` 行为。

## v20261130.0108

- 移除未使用的旧配置重载与数据库 API、不可达的状态复制和 callback 分支、遗留辅助函数、未能验证其声明目的的测试、空测试文件及未使用的 CI 输出。保留现行配置重载、备份、TrafficFlow 同步、操作系统专用 snapshot 与文档路径排除逻辑。

## v20261127.1753

- 移除未使用的周期应用选项、DNS 解析器与 RA observer 的重复状态／事件历史、DHCP relay 的 socket／API 直送路径、旧的进程内 healthcheck runner，以及独立和内置 DPI classifier。保留守护进程实时状态、DHCP 通知持久队列、独立 healthcheck unit 与 ndpi-agent 直接分类。

## v20261127.1548

- DNS 解析器将监听器异常退出和应答发送失败视为错误，在缓存锁外记录事件，并且仅在上游 DNS 服务器状态发生变化时记录恢复正常或不可用事件。

## v20261126.1233

- DHCP 租约删除后仍可正向及反向解析固定预留的主机名。

## v20261119.1122

- DNS 缓存应答返回剩余 TTL。BGP 同步一次读取所有本机 IPv4 地址。连接历史保留未进入明细样本的活动连接。主 Debian 软件包使用 xz 压缩。

## v20261118.1332

- 修正动态 BGP 对等体的条件判断，统一资源类型和日志路径的解析。诊断以只读方式打开状态数据库。简化事件历史、定期观测和打包流程，改用 esbuild 构建 Web Console。

## v20261117.0407

- 将主单元所有权统一到 Debian 软件包，以服务操作替代客户端进程监督，固定生成单元的权限，让 DHCP fingerprint watcher 随 dnsmasq 运行，并将 routerd 服务归入 `routerd.slice`。移除 `render systemd-service`；主进程 Telemetry 变更需要重启。卸载保留 drop-in 与持久数据。

## v20261117.0008

- 修复systemd保留不存在的routerd辅助单元信息时，Debian软件包更新或重新安装失败的问题。

## v20261116.2323

- 将Linux安装与更新统一为Debian软件包，保留现有配置，并在软件包安装时管理服务的停止与启动。

## v20261115.1721

- 移除浏览器配置向导，改为发布包含所有资源类型YAML定义的Markdown文档。

## v20261114.0631

### Fixed

- 将空的 IPv4 地址列表视为尚未配置的 IPIP 接口，让首次启动可继续配置地址。
- Live ISO 使用现有 casper `noprompt` 选项，移除重启时等待介质移除确认的交互步骤。

## v20261114.0607

### Changed

- 简化类型化配置访问、SQLite 存储层、状态转换、事件处理、MTU 选择、SAM 输入解码及 Linux IPIP 观测，移除未使用的兼容路径及测试专用代码。
- 将 PD 租约集中至单一权威状态并统一存储字段定义，保留身份、期限及旧前缀。

### Fixed

- daemon 重启后恢复匹配的已应用配置世代。
- 配置变更时停止旧 EventRule 的待处理计时器，并在配置保存成功后清理过时状态。

[Release history](https://github.com/imksoo/routerd/releases)
