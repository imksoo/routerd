---
title: 變更記錄
---

# 變更記錄

routerd 的版本歷程。格式遵循 [Keep a Changelog](https://keepachangelog.com/zh-TW/)。
變更分類為「新增」「變更」「棄用」「移除」「修正」「安全性」。
但版號不採用 Semantic Versioning，而是使用日期與時間型的 `vYYYYMMDD.HHmm` 格式。
本軟體仍在 v1alpha1 階段，版本之間可能含有破壞性變更。

## Unreleased

## v20270102.1014

### 新增

- DHCPv4Server 新增 `spec.additionalRanges`，可在同一 LAN 上指定不連續的範圍，沿用主要集區的租期與選項，不分配間隙內的位址。

## v20261230.1609

- Live ISO 開機時從 `spec.sshAuthorizedKeys` 還原 ubuntu 的 SSH 登入公鑰。

## v20261226.0244

- **不相容變更：** 載入設定時，型別中未定義的欄位現在會報錯。範圍包括 Router 以及各資源 `metadata`、`spec` 的所有層級。以前這些欄位會被靜默忽略，因此難以發現殘留的舊欄位和拼寫錯誤。對於這樣的設定，`routerd validate` 會失敗，routerd 也不會啟動。升級前請用新版本的 `routerd validate` 檢查。如果已儲存的世代含有此類欄位，`routerd rollback` 也無法還原到該世代。YAML 別名只能引用在同一個 `spec` 內定義的錨點。
- **不相容變更：** 刪除 `MobilityPool` 的 `ownershipDiscovery.allowEmptyAfter`。仍保留該欄位的設定會載入失敗。
- 本地 `MobilityPool` 的網段僅僅沒有偵測到用戶端時，不再顯示為 `Pending`。位址池為 `Ready`，偵測情況透過 `discoveryPhase: NoClients` 和原因單獨顯示。`Pending` 現在表示用戶端觀察器未執行、正在啟動，或偵測到的用戶端尚未判定為本機所有。本地探索以 `discoveryLastObservedAt` 取代 `discoveryCompletedAt`，並刪除 `discoveryFreshUntil`。

## v20261225.0727

- DHCPv6-PD 用戶端以已儲存且仍有效的租約啟動時，routerd 現在會立即讀取其狀態。先前讀取狀態的控制器沒有訂閱常駐程式就緒事件，VRRP 接管後委派可能保持 `Pending` 數秒，直到下一次定期讀取。

## v20261224.1748

- 更新 Debian 套件時，不再於解包前停止 routerd 及其輔助服務。替換檔案後先重新啟動 routerd，再逐一重新啟動仍在執行舊二進位檔的輔助服務。降級與移除時仍會先停止所有服務。更新到本版本時仍會執行上一版套件的停止腳本，因此從下一次更新起中斷才會縮短。
- 回應同一資源變化的控制器現在各自獨立執行，不再逐一排隊。VRRP 接管後，發布 VIP 時不再等待無關的處理完成，例如透過 SSH 向對端同步 DHCP 租約。
- 資源的 `when` 條件變為假時，其狀態現在只由一處寫入，而不是由每個控制器寫入。VRRP 接管時，原主機不再多次重寫相同的狀態。
- VRRP 控制器發現 keepalived 已停止並將其重新啟動時，不再重新讀取過期的 MASTER 角色，而是在本輪處理中撤下延遲發布的 VIP。keepalived 會在一秒後中斷停止時的通知，因此 VIP 可能會重新加到已不是 MASTER 的節點上。
- 刪除了清理 2026-07-31 之前版本遺留的靜態 VirtualAddress 狀態的相容處理。此後的版本已完成這項一次性清理。

## v20261223.0113

- **不相容變更：** 移除 `RouterdCluster` 與 `VXLANTunnel.spec.when`。設定中仍保留任一項時將無法載入。一般 VXLAN、VRRP 與 VIP、DHCP 租約同步、NAT44 同步和 SAM 維持不變。(#1435)
- **不相容變更：** 移除 `FirewallRule.spec.port`，請改用 `spec.destinationPorts`。為避免連接埠條件被靜默捨棄，舊欄位會造成載入錯誤。(#1457)
- **不相容變更：** 移除 `NAT44Rule` 的 `outboundInterface`、`sourceCIDRs`、`translation` 形式，請使用 `type`、`egressInterface` 或 `egressPolicyRef`，以及 `sourceRanges`。舊形式無法通過驗證。(#1457)
- **不相容變更：** 從 `EgressRoutePolicy` 的候選與目標中移除 `routeTable` 和 `metric`，請使用 `table` 和 `routeMetric`。殘留的 `routeTable` 會造成驗證錯誤。殘留的 `metric` 能通過 `routerd validate`，但會被忽略，路由度量值將變為 50。(#1457)
- 移除從未影響執行時行為的 `ManagementAccess.spec.allowSourceCIDRs` 和 `FirewallPolicy.spec.sameRoleAccept`。殘留值會被忽略。(#1457)
- `plan`、`check` 和 dry-run 不再啟動套用控制器。`check` 和 dry-run 在暫存目錄中檢查產生的 dnsmasq 設定；僅在指定 `--status-file` 時，dry-run 才寫入結果檔案。(#1434)
- 流量記錄不再取得未使用的 conntrack 統計，也不再重複轉換相同明細。連線結束的判斷仍使用全部鍵。(#1452)
- 將 DHCPv4 與 PPPoE 狀態取得、事件比對、CLI Kind 別名、dnsmasq hosts 產生和 NAT44 同步準備合併為共用處理。設定和 CLI 別名維持不變。(#1456)

## v20261203.0144

- 在寫入 FIB 路由前準備 proxy ARP 的來源位址，使 SAM 首次啟動時無需手動設定位址即可收斂。(#1433)

## v20261201.0619

- 移除不會影響執行階段行為的設定項目、被忽略的命令列參數和未連接的 DHCPv6 callback endpoint。保留 DHCP 通告的 DNS、租約衍生 DNS 記錄、PD 用戶端和現行 control API。
- 從 BGP、事件傳遞、常駐程式用戶端、controller、renderer 和狀態輸出中移除未讀狀態、未使用覆寫入口、重複驗證和測試專用入口。
- 維持公開 schema URL 不變，同時不再提交第二份相同副本，改為從 `schemas/` 正本產生網站發布檔案。
- 移除型別化驗證後重複的 SAM/FIB 檢查、未使用的 SQLite immutable 讀取和常駐程式中繼資料、測試專用的歷程上限調整，以及殘留的未使用 helper 與 wrapper。保留跨 pool 重疊拒絕、live WAL 讀取、BGP unit 路徑和固定 20 筆錯誤歷程。
- 移除殘留的未使用日誌 prune 入口、getter、資源參照 adapter 與測試專用相容 wrapper。維持交易內保留期限處理、DHCPv6 重試與 PD 到期處理，以及 SAM/FIB 原則行為不變。
- 移除 DNS 解析器 service unit 產生與 HybridRoute reconcile 中未使用的設定正規化及 context 參數。維持執行階段驗證、daemon 重新載入時的正規化、HybridRoute 狀態計算與 `--once` 行為。

## v20261130.0108

- 移除未使用的舊設定重新載入與資料庫 API、無法到達的狀態複製和 callback 分支、遺留輔助函式、未能驗證其聲明目的的測試、空白測試檔案及未使用的 CI 輸出。保留現行設定重新載入、備份、TrafficFlow 同步、作業系統專用 snapshot 與文件路徑排除邏輯。

## v20261127.1753

- 移除未使用的週期套用選項、DNS 解析器與 RA observer 的重複狀態／事件歷程、DHCP relay 的 socket／API 直送路徑、舊的程序內 healthcheck runner，以及獨立與內建 DPI classifier。保留常駐程式即時狀態、DHCP 通知持久佇列、獨立 healthcheck unit 與 ndpi-agent 直接分類。

## v20261127.1548

- DNS 解析器將監聽器異常結束及回應傳送失敗視為錯誤，在快取鎖之外記錄事件，並且只在上游 DNS 伺服器狀態改變時記錄恢復正常或無法使用的事件。

## v20261126.1233

- DHCP 租約刪除後仍可正向及反向解析固定位址保留的主機名稱。

## v20261119.1122

- DNS 快取回應傳回剩餘 TTL。BGP 同步一次讀取所有本機 IPv4 位址。連線歷史保留未納入明細樣本的活動連線。主要 Debian 套件改用 xz 壓縮。

## v20261118.1332

- 修正動態 BGP 對等節點的條件判斷，統一資源類型與日誌路徑的解析。診斷以唯讀方式開啟狀態資料庫。簡化事件歷史、定期觀測及封裝流程，改用 esbuild 建置 Web Console。

## v20261117.0407

- 將主單元擁有權統一到 Debian 套件，以服務操作取代用戶端程序監督，固定產生單元的權限，讓 DHCP fingerprint watcher 隨 dnsmasq 執行，並將 routerd 服務歸入 `routerd.slice`。移除 `render systemd-service`；主程序 Telemetry 變更需要重新啟動。移除套件時保留 drop-in 與持久資料。

## v20261117.0008

- 修正systemd保留不存在的routerd輔助單元資訊時，Debian套件更新或重新安裝失敗的問題。

## v20261116.2323

- 將Linux安裝與更新統一為Debian套件，保留既有設定，並在套件安裝時管理服務的停止與啟動。

## v20261115.1721

- 移除瀏覽器設定精靈，改為發布包含所有資源種類YAML定義的Markdown文件。

## v20261114.0631

### Fixed

- 將空的 IPv4 位址清單視為尚未設定的 IPIP 介面，讓首次啟動可繼續配置位址。
- Live ISO 採用既有 casper `noprompt` 選項，移除重新啟動時等待媒體移除確認的互動步驟。

## v20261114.0607

### Changed

- 簡化型別化設定存取、SQLite 儲存層、狀態轉換、事件處理、MTU 選擇、SAM 輸入解碼與 Linux IPIP 觀測，移除未使用的相容路徑及測試專用程式碼。
- 將 PD 租約集中至單一權威狀態並統一儲存欄位定義，保留身分、期限及舊前綴。

### Fixed

- daemon 重新啟動後恢復相符的已套用設定世代。
- 設定變更時停止舊 EventRule 的待處理計時器，並於設定儲存成功後清理過時狀態。

[Release history](https://github.com/imksoo/routerd/releases)
