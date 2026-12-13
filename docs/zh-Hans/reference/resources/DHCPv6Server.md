# DHCPv6Server

[各资源的配置](../resources.md#dhcpv6server) · [Kind/name · when · dependsOn](../common-fields.md)

`apiVersion: net.routerd.net/v1alpha1` · `metadata.name`

使用共用 dnsmasq 进程提供 LAN DHCPv6 地址或信息服务及相关 RA 行为。

## 指定条件与引用关系

- 当前实时写入与旧静态渲染不同：需要 interface，仅 delegatedAddress 不建立实时范围，dnsSource/selfAddressPolicy 不提供自身 DNS，ra-only 也走 stateless 分支。请用下列明确字段并确认实际 DHCP/RA 流量。
- 常规验证限制 delegatedAddress 的 mode 为 stateless/ra-only。没有 delegatedAddress 时，所有非 stateless 模式（含 ra-only）均须有效 IPv6 起止值。domainSearch/domainSearchFrom 互斥，DNS/SNTP 固定与动态来源可并用。
- 资源共用一个 dnsmasq，constructor 使用实际接口的 /64。Applied 仅记录协调成功，不代表客户端取得租约、收到 RA 或安装默认路由；已移除 ready_when 会被拒绝。

## 配置语法

这是说明用语法，不是可直接复制的YAML。未加括号的字段在父条目内必填；`[ ... ]`表示按条件可省略，`<类型>`为替换值，`(a | b)`表示选项。选填父条目内仍可能有必填子条目。条件必填、互斥与实际默认值请见下表；常规YAML请使用链接示例。

```text
- apiVersion: net.routerd.net/v1alpha1
  kind: DHCPv6Server
  metadata:
    name: "<name>"
  spec:
    [ addressPool:
        [ end: <string> ]
        [ leaseTime: <string> ]
        [ start: <string> ]
    ]
    [ configPath: <string> ]
    [ defaultRoute: <boolean> ]
    [ delegatedAddress: <string> ]
    [ dependsOn:
        -
          [ equals: <string> ]
          [ field: <string> ]
          [ notEmpty: <boolean> ]
          [ optional: <boolean> ]
          [ phase: <string> ]
          resource: <string>
    ]
    [ dnsServerFrom:
        -
          field: <string>
          [ optional: <boolean> ]
          resource: <string>
    ]
    [ dnsServers:
        - <string>
    ]
    [ dnsSource: ("self" | "static" | "none") ]
    [ domainSearch:
        - <string>
    ]
    [ domainSearchFrom:
        -
          field: <string>
          [ optional: <boolean> ]
          resource: <string>
    ]
    [ interface: <string> ]
    [ leaseFile: <string> ]
    [ leaseTime: <string> ]
    [ listenInterfaces:
        - <string>
    ]
    [ logDHCP: <boolean> ]
    [ managed: <boolean> ]
    [ mode: ("stateless" | "stateful" | "both" | "ra-only") ]
    [ pidFile: <string> ]
    [ rapidCommit: <boolean> ]
    [ role: ("server" | "transit") ]
    [ selfAddressPolicy: <string> ]
    [ server: ("dnsmasq") ]
    [ sntpServerFrom:
        -
          field: <string>
          [ optional: <boolean> ]
          resource: <string>
    ]
    [ sntpServers:
        - <string>
    ]
    [ stickyHoldDays: <integer> ]
    [ when:
        [ state:
            [ <name>:
                [ contains: <string> ]
                [ equals: <string> ]
                [ exists: <boolean> ]
                [ for: <string> ]
                [ in:
                    - <string>
                ]
                [ maxAge: <string> ]
                [ status: ("set" | "unset" | "unknown") ]
            ]
        ]
    ]
```

## 字段含义与默认值

选填父条目的必填子条目仅在使用父条目时需要。其他具体条件列于说明；`[ ... ]`选项仍可能需要择一。

| YAML | 指定要求 | 类型与限制 | 字段含义与默认值 |
| --- | --- | --- | --- |
| `spec.server` | *选填* | string; enum=["dnsmasq"] | 可选 dnsmasq，默认也为 dnsmasq，不接受其他后端；实时服务与 DHCPv4/RA 共用。 |
| `spec.managed` | *选填* | boolean | 布尔值默认 false，当前实时服务写入器与控制器不以此禁用更改。 |
| `spec.role` | *选填* | string; enum=["server", "transit"] | server/transit，验证与静态渲染默认 server；当前实时写入不以 transit 抑制服务。 |
| `spec.listenInterfaces` | *选填* | array | 可选已声明逻辑接口，均验证存在。提供 delegatedAddress 且列表非空时，须包含该地址资源接口。用于地址族及防火墙规划，但当前实时地址池仍需 interface 本身。 |
| `spec.logDHCP` | *选填* | boolean | 默认 false，静态渲染可输出 log-dhcp，但当前实时写入不使用。 |
| `spec.stickyHoldDays` | *选填* | integer; minimum=0 | 非负天数，默认 0 禁用。dnsmasq 正值将分配保留于 dhcp-sticky.db 供重用；运行时对全部 IPv6 事件采用 IPv6 服务器最大值，不按接口。DHCPv6ServerLeaseSync 不复制此数据库。 |
| `spec.interface` | **条件必填** | string | 已声明的逻辑 LAN 接口，即使验证允许仅有 delegatedAddress，当前实时写入仍需要，省略则跳过地址池生成。 |
| `spec.delegatedAddress` | **条件必填** | string | 可选现有 IPv6DelegatedAddress 裸名。静态渲染可派生接口、前缀与自身 DNS，但当前实时写入直接用 interface/constructor，不以此替代。设置后验证限制 mode 为 stateless 或 ra-only。 |
| `spec.mode` | *选填* | string; enum=["stateless", "stateful", "both", "ra-only"] | 默认 stateless；stateful 使用指定的地址范围，both 加 slaac。当前实时写入将 ra-only 同样送入 ra-stateless 默认分支，不能实际禁用 DHCPv6 信息服务。无 delegatedAddress 时验证也要求 ra-only 提供地址池。 |
| `spec.addressPool` | **条件必填** | object | IPv6 有状态分配范围，未有 delegatedAddress 且非 stateless 时必填；stateless 不作分配范围，端点不自动补入。 |
| `spec.addressPool.start` | **条件必填** | string | IPv6 起始地址，包含端点且 <= end；起止地址必须在同一个 /64 内。位于 ::/64 时通过 constructor 使用接口前缀，其他范围则保留指定的前缀。 |
| `spec.addressPool.end` | **条件必填** | string | IPv6 结束地址，包含端点且 >= start，与 start 配对。 |
| `spec.addressPool.leaseTime` | *选填* | string | 后端时长，优先于 leaseTime；空值按 leaseTime、12h 补足，此处不按 Go duration 解析。 |
| `spec.defaultRoute` | *选填* | boolean | 布尔值默认 false，静态渲染可控制默认路由器期限，但当前实时写入不读取。DHCPv6 本身不分发 IPv6 默认路由。 |
| `spec.dnsSource` | *选填* | string; enum=["self", "static", "none"] | 验证 self/static/none，静态默认 self，static 需 dnsServers。当前实时写入忽略选择器，仅用明确 dnsServers/dnsServerFrom，none 也不抑制这些明确选项。 |
| `spec.selfAddressPolicy` | *选填* | string | 可选现有 SelfAddressPolicy 裸名，即使当前实时 LAN 生成不使用仍验证存在；供旧静态自身 DNS 选择。 |
| `spec.dnsServers` | *选填* | array | 可选固定 IPv6 DNS 列表，默认空，与 dnsServerFrom 合并输出带标签 option6:dns-server，不启动 DNS 监听。 |
| `spec.dnsServerFrom` | *选填* | array | 可选通用 resource/field 来源列表，optional 默认 false；必要缺值即使有固定 DNS 仍为 Pending，此读取器不完整验证所有状态值地址族便传入。 |
| `spec.sntpServers` | *选填* | array | 可选固定 IPv6 SNTP 列表，默认空，与 sntpServerFrom 合并输出带标签 option6:sntp-server，不启动 NTP 守护进程。 |
| `spec.sntpServerFrom` | *选填* | array | 可选通用状态来源列表，必要或可选阻挡行为同 dnsServerFrom，默认无引用。 |
| `spec.domainSearch` | *选填* | array | 可选单一域名字符串列表，默认空，不可含空白、斜线或逗号，与 domainSearchFrom 互斥，输出带标签 option6:domain-search。 |
| `spec.domainSearchFrom` | *选填* | array | 可选来源限 DNSZone/<name>、field: zone，须存在，可先读声明值。必要缺值阻挡服务器，optional true 跳过缺值，与 domainSearch 互斥。 |
| `spec.leaseTime` | *选填* | string | addressPool.leaseTime 之后的后端时长替代值，默认 12h。 |
| `spec.rapidCommit` | *选填* | boolean | 布尔值默认 false，当前输出带标签 option6:rapid-commit，不另输出 dnsmasq dhcp-rapid-commit 指令，不能仅据此证明协商成两消息 Rapid Commit。 |
| `spec.configPath` | *选填* | string | 可选解码字符串，默认空，当前控制器使用共用 dnsmasq 选项而非此资源路径。 |
| `spec.pidFile` | *选填* | string | 可选解码字符串，默认空，当前控制器使用共用 dnsmasq 选项而非此资源路径。 |
| `spec.leaseFile` | *选填* | string | 可选租约文件路径，默认 <StateDir>/dnsmasq/dnsmasq.leases；单一服务共用，所有 DHCPv4/6 明确 leaseFile 须一致，否则实时生成失败。 |
| `spec.dependsOn` | *选填* | array | 接受通用依赖列表并验证引用，默认空。当前实时 DHCPv6 服务器写入与状态路径不评估此列表，不能作可靠服务条件；动态值要求及 when 另行评估。 |
| `spec.when` | *选填* | object | 可选通用条件，默认无条件；为假时从有效配置排除并为 Pending/WhenFalse。 |

实现: [pkg/api/specs.go](https://github.com/imksoo/routerd/blob/main/pkg/api/specs.go) · [pkg/config/validate_dhcp.go](https://github.com/imksoo/routerd/blob/main/pkg/config/validate_dhcp.go) · [pkg/config/validate.go](https://github.com/imksoo/routerd/blob/main/pkg/config/validate.go) · [pkg/controller/chain/chain.go](https://github.com/imksoo/routerd/blob/main/pkg/controller/chain/chain.go) · [pkg/controller/chain/phase2.go](https://github.com/imksoo/routerd/blob/main/pkg/controller/chain/phase2.go) · [pkg/render/dnsmasq.go](https://github.com/imksoo/routerd/blob/main/pkg/render/dnsmasq.go) · [cmd/routerd/runtime_services.go](https://github.com/imksoo/routerd/blob/main/cmd/routerd/runtime_services.go) · [pkg/platform/platform.go](https://github.com/imksoo/routerd/blob/main/pkg/platform/platform.go)

## 可引用的状态字段

常规状态引用验证接受此 Kind 的下列字段名称。列于允许列表不保证目前有值，请检查实际状态。这些是输出，不是 YAML spec 配置。

`phase`, `interface`, `dnsServers`, `sntpServers`, `configPath`, `dryRun`

[配置示例](https://github.com/imksoo/routerd/blob/main/examples/dhcp-lease-sync-ha.yaml)
