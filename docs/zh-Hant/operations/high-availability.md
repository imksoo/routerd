# High availability

`RouterdCluster` 透過輕量的檔案式租約，控制產生器與套用處理的行為，與 VIP 的擁有權相互獨立。VIP 由哪台路由器持有由 keepalived 或 CARP 決定，routerd 則透過租約決定哪個節點可以變更主機設定。

領導節點持有 `spec.leasePath` 的排他鎖，並在 `spec.leaseTTL` 到期前續租。每一代控制器都會重新判斷租約狀態。若無法儲存判斷結果，routerd 會釋放已取得的鎖並中止該代控制器的啟動。

在待機節點上，`serve` 繼續觀測本機狀態。它在暫存目錄中檢查 dnsmasq，保留現用的防火牆、NAT 和路徑 MTU 設定檔。待機節點略過 SSH 主機金鑰更新、日誌清理、SAM 註冊、移動性變更和供應商操作。服務控制器仍會停止由 routerd 管理的本機 DHCP 和 PPPoE 用戶端以及 RA 和 ARP 觀測器。節點升為領導節點後，新一代控制器恢復正常套用設定。

待機節點不向 DNS 解析器轉送 DHCP 事件。每一代領導節點都會讓相關解析器重新讀取一次租約，即使設定未變。切換前請同步 `DNSZone.spec.dhcpDerived.leaseFile`。省略此項時，設有 `sources` 的區域使用本機 DHCP 伺服器的租約檔案（如有）。讀取失敗時保留執行中的區域，並設定 `reloadPending` 以便重試。請用沒有固定保留或 Sticky 保留的用戶端驗證動態租約新增與刪除後的正向解析及 PTR。

待機節點上的單次 `apply` 會建立計畫並記錄叢集狀態，略過主機設定變更。NAT44 事件串流同步僅在常駐的 `serve` 中執行。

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

若要在同一主機上只保留一個 routerd 處理程序，本地路徑即已足夠。
若要在多台主機間選出單一套用處理程序，請使用 advisory lock 能正確運作的共用檔案系統路徑。

最小設定範例請參閱 `examples/ha-2-node.yaml`。
