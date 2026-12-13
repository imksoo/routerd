# 日志存储

routerd 将长期状态与运行日志分开存储。

Linux 的默认配置如下：

| 文件 | 用途 | 标准保存期限 |
| --- | --- | --- |
| `/var/lib/routerd/routerd.db` | 资源状态与事件表 | 事件 24 小时 |
| `/var/lib/routerd/dns-queries.db` | `routerd-dns-resolver` 的 DNS 查询历史 | 30 天 |
| `/var/lib/routerd/traffic-flows.db` | 从 conntrack 建立的流量历史 | 30 天 |
| `/var/lib/routerd/firewall-logs.db` | accept、drop、reject 的防火墙日志 | 90 天 |

FreeBSD 上，相同的数据库名称存放于 `/var/db/routerd` 之下。

日志表的字段名称以方便转换为 OpenTelemetry 日志属性的方式命名。
`traffic-flows.db` 中为 nDPI 与 TLS SNI 预留了字段，
但当前尚未实现向这些字段写入的处理，将在后续实现中添加。

`LogRetention` 依信号单位删除旧有数据行，
也可执行 SQLite 的 incremental vacuum。DB 文件路径不出现在配置中，
routerd 从生成事件、DNS 查询、流量、防火墙事件的资源中导出。

`trafficFlows` 的保留期从记录的结束时间（`ts_ended`）算起。
无论是否归档，均保留没有结束时间的记录。若监控中断，这些记录会保留到同步成功并记录结束时间为止。
查询流量时仍按开始时间筛选。

指定 `LogRetention.spec.sinks` 时，请选择已启用且接收 `info` 记录的 `file` 或 `webhook`。
如果只指定 syslog、journald 或 OTLP，归档删除会停止。每批须完成文件写入与同步，
或收到每条 webhook POST 的 2xx 响应，才能删除。接收端应在保存记录后返回 2xx。
重试时可能收到重复记录。

升级前运行 `routerd validate --config <path>`。若配置的归档目标均不符合要求，会显示警告。
可用空间和保存结果需另行确认。删除 `sinks` 会使过期记录未经归档就被删除。

下例的 `/var/lib/routerd/logs/archive.jsonl` 也包含普通事件。筛选 `command=log-retention`，
按 `router` 和 `fields.signal` 分组，将 `fields.record` 中的 JSON 与原始记录核对。
区分重试记录和归档期间更新而保留的记录。轮转时重命名文件，确认当前批次写入完毕且副本已保存后再删除原文件。

事件日志仍有独立的 24 小时、10 万条和 64 MiB 逻辑负载上限，先达到的上限生效。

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

确认时使用以下命令：

```sh
routerctl get dns-queries --limit 100
routerctl get traffic-flows --limit 100
routerctl get firewall-logs --limit 100
```
