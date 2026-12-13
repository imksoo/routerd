# TrafficFlowLog

[各资源的配置](../resources.md#trafficflowlog) · [Kind/name · when · dependsOn](../common-fields.md)

`apiVersion: net.routerd.net/v1alpha1` · `metadata.name`

将连接快照记录至 SQLite 流量数据库，并可从 DPI 缓存补充信息。不是抓包，也不记录每个数据包。

## 指定条件与引用关系

- TrafficFlowLog 最多可声明一个，包括停用的资源。启用后，记录、查询和保留处理使用同一个数据库。
- 通常每 30 秒获取连接列表。成功时使用所有连接的键判断哪些连接已结束，明细和指标最多使用 10000 条。获取失败时不更新记录。
- DPI 补充会读取第一个启用的 FirewallEventLog 数据库，使用一小时内符合连接组合的分类缓存。include 标志不保证成功补充；两者均 false 时仍可使用可用缓存。保留期限由 LogRetention 的 trafficFlows 管理。

## 配置语法

这是说明用语法，不是可直接复制的YAML。未加括号的字段在父条目内必填；`[ ... ]`表示按条件可省略，`<类型>`为替换值，`(a | b)`表示选项。选填父条目内仍可能有必填子条目。条件必填、互斥与实际默认值请见下表；常规YAML请使用链接示例。

```text
- apiVersion: net.routerd.net/v1alpha1
  kind: TrafficFlowLog
  metadata:
    name: "<name>"
  spec:
    [ enabled: <boolean> ]
    [ includeApplicationLayer: <boolean> ]
    [ includeTLSSNI: <boolean> ]
    [ path: <string> ]
    [ source: ("" | "conntrack") ]
```

## 字段含义与默认值

选填父条目的必填子条目仅在使用父条目时需要。其他具体条件列于说明；`[ ... ]`选项仍可能需要择一。

| YAML | 指定要求 | 类型与限制 | 字段含义与默认值 |
| --- | --- | --- | --- |
| `spec.enabled` | *选填* | boolean | 默认 false。true 启用所选资源的记录，不会使不可用的连接来源变为可用。 |
| `spec.path` | **条件必填** | string | 启用时须指定首尾不含空白的 SQLite 路径。停用或未声明时，默认数据库中的历史记录仍可查询并适用保留规则。 |
| `spec.source` | *选填* | string; enum=["", "conntrack"] | 仅接受省略或 conntrack，实际标签默认 conntrack。不用于选择其他采集器或任意后端名称。 |
| `spec.includeApplicationLayer` | *选填* | boolean | 默认 false。与 enabled 同为 true 时，仅在 FirewallEventLog 也启用时添加 Linux DPI 观察规则，并在 applicationLayer 状态记录共享 nDPI 代理程序。此字段本身不启动 DPI 服务，也不保证分类结果。 |
| `spec.includeTLSSNI` | *选填* | boolean | 默认 false。与 enabled 同为 true 时，请求使用 FirewallEventLog 的同一观察流程。此字段不会启动 DPI 服务、解密 TLS、保证采集 SNI，或独立控制存储字段的脱敏。 |

实现: [pkg/api/specs.go](https://github.com/imksoo/routerd/blob/main/pkg/api/specs.go) · [pkg/config/validate_firewall.go](https://github.com/imksoo/routerd/blob/main/pkg/config/validate_firewall.go) · [pkg/controller/conntrackobserver/controller.go](https://github.com/imksoo/routerd/blob/main/pkg/controller/conntrackobserver/controller.go) · [pkg/render/dpi_systemd.go](https://github.com/imksoo/routerd/blob/main/pkg/render/dpi_systemd.go) · [pkg/render/nftables.go](https://github.com/imksoo/routerd/blob/main/pkg/render/nftables.go) · [pkg/controller/chain/logretention.go](https://github.com/imksoo/routerd/blob/main/pkg/controller/chain/logretention.go)

## 可引用的状态字段

常规状态引用验证接受此 Kind 的下列字段名称。列于允许列表不保证目前有值，请检查实际状态。这些是输出，不是 YAML spec 配置。

`phase`, `path`
