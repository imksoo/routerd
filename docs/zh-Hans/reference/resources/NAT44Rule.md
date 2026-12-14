# NAT44Rule

[各资源的配置](../resources.md#nat44rule) · [Kind/name · when · dependsOn](../common-fields.md)

`apiVersion: net.routerd.net/v1alpha1` · `metadata.name`

通过输出接口或 EgressRoutePolicy 所选设备转换路由 IPv4 源地址。NAT 本身不允许转发，也不分配转换地址。

## 指定条件与引用关系

- 运行控制器请使用 type + egressInterface/egressPolicyRef + sourceRanges。type 必须为 masquerade/snat；至少一个输出选择与一个 IPv4 源范围必填。两种输出选择均有时，egressInterface 优先。
- snat 必须且只能提供 snatAddress 或 snatAddressFrom 其中之一；masquerade 禁止两者。动态来源遵循通用 resource/field 验证，无可用地址时维持 Pending；optional 不会跳过 SNAT 地址需求。
- Linux 将 destinationCIDRs 与 destinationSetRefs 作 OR，再排除指定 CIDR/集合。PF 应用静态目标与排除 CIDR，但忽略两个地址集合引用列表。规则按 metadata.name 排序，不按 YAML 顺序。

## 配置语法

这是说明用语法，不是可直接复制的YAML。未加括号的字段在父条目内必填；`[ ... ]`表示按条件可省略，`<类型>`为替换值，`(a | b)`表示选项。选填父条目内仍可能有必填子条目。条件必填、互斥与实际默认值请见下表；常规YAML请使用链接示例。

```text
- apiVersion: net.routerd.net/v1alpha1
  kind: NAT44Rule
  metadata:
    name: "<name>"
  spec:
    [ destinationCIDRs:
        - <string>
    ]
    [ destinationSetRefs:
        - <string>
    ]
    [ egressInterface: <string> ]
    [ egressPolicyRef: <string> ]
    [ excludeDestinationCIDRs:
        - <string>
    ]
    [ excludeDestinationSetRefs:
        - <string>
    ]
    [ snatAddress: <string> ]
    [ snatAddressFrom:
        field: <string>
        [ optional: <boolean> ]
        resource: <string>
    ]
    [ sourceRanges:
        - <string>
    ]
    [ type: ("masquerade" | "snat") ]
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
| `spec.type` | *选填* | string; enum=["masquerade", "snat"] | 必填。masquerade 使用输出接口的地址，snat 使用指定的地址。 |
| `spec.egressInterface` | **条件必填** | string | 可选单独配置逻辑接口/隧道名称，指定时须在接口/DSLite 索引中存在，优先于 egressPolicyRef。 |
| `spec.egressPolicyRef` | **条件必填** | string | egressInterface 缺省时使用的单独 EgressRoutePolicy 名称。需要 status.phase=Applied 与非空 selectedDevice。NAT44 验证不检查存在性，错名或未解析会 Pending。 |
| `spec.sourceRanges` | **条件必填** | array | 必须指定一个以上的 IPv4 源网段。 |
| `spec.destinationCIDRs` | *选填* | array | 可选 IPv4 目标 OR 列表，默认空。Linux 与 destinationSetRefs 取并集；PF 使用静态 CIDR。 |
| `spec.destinationSetRefs` | *选填* | array | 可选已有 IPAddressSet/<name> 引用，不可重复。默认空，Linux 有效，PF 忽略。 |
| `spec.excludeDestinationCIDRs` | *选填* | array | 可选从此 NAT 选择排除的 IPv4 目标，默认空。PF 在此规则转换前生成 no-nat。 |
| `spec.excludeDestinationSetRefs` | *选填* | array | 可选已有 IPAddressSet/<name> 排除，默认空。仅 Linux 有效，PF 忽略。 |
| `spec.snatAddress` | **条件必填** | string | type=snat 的纯 IPv4 转换地址，与 snatAddressFrom 必须且只能择一。masquerade 禁用。不会分配地址。 |
| `spec.snatAddressFrom` | **条件必填** | object | 仅供 snat 的通用 resource/field/optional 来源。先读状态，再读支持的声明资源字段；无可用值时 Pending。请指定提供 IPv4 地址的字段。 |
| `spec.when` | *选填* | object | 可选通用启用条件，默认无条件。未启用或已筛除规则不纳入有效 NAT 生成。条件与模式限制请见通用字段。 |

实现: [pkg/api/specs.go](https://github.com/imksoo/routerd/blob/main/pkg/api/specs.go) · [pkg/config/validate_firewall.go](https://github.com/imksoo/routerd/blob/main/pkg/config/validate_firewall.go) · [pkg/config/diagnostics.go](https://github.com/imksoo/routerd/blob/main/pkg/config/diagnostics.go) · [pkg/config/validate.go](https://github.com/imksoo/routerd/blob/main/pkg/config/validate.go) · [pkg/controller/nat44/controller.go](https://github.com/imksoo/routerd/blob/main/pkg/controller/nat44/controller.go) · [pkg/render/nftables.go](https://github.com/imksoo/routerd/blob/main/pkg/render/nftables.go) · [pkg/render/pf.go](https://github.com/imksoo/routerd/blob/main/pkg/render/pf.go) · [pkg/apply/engine.go](https://github.com/imksoo/routerd/blob/main/pkg/apply/engine.go)

## 可引用的状态字段

常规状态引用验证接受此 Kind 的下列字段名称。列于允许列表不保证目前有值，请检查实际状态。这些是输出，不是 YAML spec 配置。

`phase`, `egressInterface`, `snatAddress`, `dryRun`

[配置示例](https://github.com/imksoo/routerd/blob/main/examples/dslite-lan-range-snat.yaml)
