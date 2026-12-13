# 日誌儲存

routerd 將長期狀態與運作日誌分開儲存。

Linux 的預設配置如下：

| 檔案 | 用途 | 標準保存期限 |
| --- | --- | --- |
| `/var/lib/routerd/routerd.db` | 資源狀態與事件表 | 事件 24 小時 |
| `/var/lib/routerd/dns-queries.db` | `routerd-dns-resolver` 的 DNS 查詢歷史 | 30 天 |
| `/var/lib/routerd/traffic-flows.db` | 從 conntrack 建立的通訊流量歷史 | 30 天 |
| `/var/lib/routerd/firewall-logs.db` | accept、drop、reject 的防火牆日誌 | 90 天 |

FreeBSD 上，相同的資料庫名稱存放於 `/var/db/routerd` 之下。

日誌表的欄位名稱以方便轉換為 OpenTelemetry 日誌屬性的方式命名。
`traffic-flows.db` 中為 nDPI 與 TLS SNI 預留了欄位，
但目前尚未實作向這些欄位寫入的處理，將在後續實作中新增。

`LogRetention` 依信號單位刪除舊有資料列，
也可執行 SQLite 的 incremental vacuum。DB 檔案路徑不出現在設定中，
routerd 從產生事件、DNS 查詢、通訊流量、防火牆事件的資源中導出。

`trafficFlows` 的保留期從記錄的結束時間（`ts_ended`）算起。
無論是否封存，均保留沒有結束時間的資料列。若監控中斷，這些資料列會保留到同步成功並記錄結束時間為止。
查詢流量時仍依開始時間篩選。

指定 `LogRetention.spec.sinks` 時，請選擇已啟用且接收 `info` 記錄的 `file` 或 `webhook`。
若只指定 syslog、journald 或 OTLP，封存刪除會停止。每批須完成檔案寫入與同步，
或收到每筆 webhook POST 的 2xx 回應，才能刪除。接收端應在儲存記錄後回傳 2xx。
重試時可能收到重複記錄。

升級前執行 `routerd validate --config <path>`。若設定的封存目的地都不符合要求，會顯示警告。
可用空間與儲存結果需另行確認。移除 `sinks` 會使過期記錄未經封存就被刪除。

下例的 `/var/lib/routerd/logs/archive.jsonl` 也包含一般事件。篩選 `command=log-retention`，
依 `router` 和 `fields.signal` 分組，將 `fields.record` 中的 JSON 與原始記錄核對。
區分重試記錄與封存期間更新而保留的記錄。輪替時重新命名檔案，確認目前批次寫入完畢且副本已儲存後再刪除原檔。

事件日誌仍有獨立的 24 小時、10 萬筆和 64 MiB 邏輯負載上限，先達到的上限生效。

```yaml
apiVersion: system.routerd.net/v1alpha1
kind: LogSink
metadata:
  name: archive
spec:
  type: file
  file:
    name: archive
---
apiVersion: system.routerd.net/v1alpha1
kind: LogRetention
metadata:
  name: default
spec:
  retention: 30d
  schedule: daily
  vacuum: true
  signals:
    - events
    - dnsQueries
    - trafficFlows
  sinks:
    - LogSink/archive
---
apiVersion: system.routerd.net/v1alpha1
kind: LogRetention
metadata:
  name: firewall-events
spec:
  retention: 90d
  schedule: daily
  vacuum: true
  signals:
    - firewallEvents
```

確認時使用以下指令：

```sh
routerctl get dns-queries --limit 100
routerctl get traffic-flows --limit 100
routerctl get firewall-logs --limit 100
```
