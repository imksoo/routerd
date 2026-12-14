# NAT44Rule

[各資源的設定](../resources.md#nat44rule) · [Kind/name · when · dependsOn](../common-fields.md)

`apiVersion: net.routerd.net/v1alpha1` · `metadata.name`

透過輸出介面或 EgressRoutePolicy 選定裝置轉換路由 IPv4 來源。NAT 本身不允許轉送，也不指派轉換位址。

## 指定條件與參照關係

- 執行控制器請使用 type + egressInterface/egressPolicyRef + sourceRanges。type 必須為 masquerade/snat；至少一個輸出選擇與一個 IPv4 來源範圍必填。兩種輸出選擇皆有時，egressInterface 優先。
- snat 必須且只能提供 snatAddress 或 snatAddressFrom 其中之一；masquerade 禁止兩者。動態來源遵循共用 resource/field 驗證，無可用位址時維持 Pending；optional 不會略過 SNAT 位址需求。
- Linux 將 destinationCIDRs 與 destinationSetRefs 作 OR，再排除指定 CIDR/集合。PF 套用靜態目的與排除 CIDR，但忽略兩個位址集合參照清單。規則依 metadata.name 排序，不依 YAML 順序。

## 設定語法

這是說明用語法，不是可直接複製的YAML。未加括號的欄位在父項目內必填；`[ ... ]`表示依條件可省略，`<型別>`為替換值，`(a | b)`表示選項。選填父項目內仍可能有必填子項目。條件必填、互斥與實際預設值請見下表；一般YAML請使用連結範例。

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

## 欄位意義與預設值

選填父項目的必填子項目僅在使用父項目時需要。其他具體條件列於說明；`[ ... ]`選項仍可能需要擇一。

| YAML | 指定要求 | 型別與限制 | 欄位意義與預設值 |
| --- | --- | --- | --- |
| `spec.type` | *選填* | string; enum=["masquerade", "snat"] | 必填。masquerade 使用輸出介面的位址，snat 使用指定的位址。 |
| `spec.egressInterface` | **條件必填** | string | 選用單純設定邏輯介面/通道名稱，指定時須在介面/DSLite 索引中存在，優先於 egressPolicyRef。 |
| `spec.egressPolicyRef` | **條件必填** | string | egressInterface 缺省時使用的單純 EgressRoutePolicy 名稱。需要 status.phase=Applied 與非空 selectedDevice。NAT44 驗證不檢查存在性，錯名或未解析會 Pending。 |
| `spec.sourceRanges` | **條件必填** | array | 必須指定一個以上的 IPv4 來源網段。 |
| `spec.destinationCIDRs` | *選填* | array | 選用 IPv4 目的 OR 清單，預設空。Linux 與 destinationSetRefs 取聯集；PF 使用靜態 CIDR。 |
| `spec.destinationSetRefs` | *選填* | array | 選用既有 IPAddressSet/<name> 參照，不可重複。預設空，Linux 有效，PF 忽略。 |
| `spec.excludeDestinationCIDRs` | *選填* | array | 選用從此 NAT 選擇排除的 IPv4 目的，預設空。PF 在此規則轉換前產生 no-nat。 |
| `spec.excludeDestinationSetRefs` | *選填* | array | 選用既有 IPAddressSet/<name> 排除，預設空。僅 Linux 有效，PF 忽略。 |
| `spec.snatAddress` | **條件必填** | string | type=snat 的純 IPv4 轉換位址，與 snatAddressFrom 必須且只能擇一。masquerade 禁用。不會指派位址。 |
| `spec.snatAddressFrom` | **條件必填** | object | 僅供 snat 的共用 resource/field/optional 來源。先讀狀態，再讀支援的宣告資源欄位；無可用值時 Pending。請指定提供 IPv4 位址的欄位。 |
| `spec.when` | *選填* | object | 選用共用啟用條件，預設無條件。未啟用或已篩除規則不納入有效 NAT 產生。條件與結構描述限制請見共用欄位。 |

實作: [pkg/api/specs.go](https://github.com/imksoo/routerd/blob/main/pkg/api/specs.go) · [pkg/config/validate_firewall.go](https://github.com/imksoo/routerd/blob/main/pkg/config/validate_firewall.go) · [pkg/config/diagnostics.go](https://github.com/imksoo/routerd/blob/main/pkg/config/diagnostics.go) · [pkg/config/validate.go](https://github.com/imksoo/routerd/blob/main/pkg/config/validate.go) · [pkg/controller/nat44/controller.go](https://github.com/imksoo/routerd/blob/main/pkg/controller/nat44/controller.go) · [pkg/render/nftables.go](https://github.com/imksoo/routerd/blob/main/pkg/render/nftables.go) · [pkg/render/pf.go](https://github.com/imksoo/routerd/blob/main/pkg/render/pf.go) · [pkg/apply/engine.go](https://github.com/imksoo/routerd/blob/main/pkg/apply/engine.go)

## 可參照的狀態欄位

一般狀態參照驗證接受此 Kind 的下列欄位名稱。列於允許清單不保證目前有值，請檢查實際狀態。這些是輸出，不是 YAML spec 設定。

`phase`, `egressInterface`, `snatAddress`, `dryRun`

[設定範例](https://github.com/imksoo/routerd/blob/main/examples/dslite-lan-range-snat.yaml)
