---
title: 変更履歴
---

# 変更履歴

routerd のリリース履歴です。形式は [Keep a Changelog](https://keepachangelog.com/ja/) に準拠します。
変更は「追加」「変更」「非推奨」「削除」「修正」「セキュリティ」に分類します。
ただし版番号は Semantic Versioning ではなく、日付と時刻に基づく `vYYYYMMDD.HHmm` 形式を使います。
ソフトウェアは v1alpha1 段階のため、リリース間で破壊的変更を含むことがあります。

## Unreleased

## v20270102.1014

### 追加

- DHCPv4Server の `spec.additionalRanges` で同じ LAN に離れた配布範囲を追加できます。範囲の間は配布せず、主プールのリース期間とオプションを共有します。

## v20261230.1609

- Live ISO の起動時に `spec.sshAuthorizedKeys` から ubuntu の SSH ログイン用公開鍵を復元します。

## v20261226.0244

- **互換性のない変更：** 設定の読み込みで、型にない項目をエラーにしました。Routerと、各リソースの`metadata`・`spec`のすべての階層が対象です。これまでは黙って無視していたので、残った古い項目や名前の誤りに気づけませんでした。該当する設定では`routerd validate`が失敗し、routerdは起動しません。更新の前に、新しい版の`routerd validate`で確かめてください。型にない項目を含む保存済みの世代には、`routerd rollback`でも戻せません。YAMLのアンカーは、同じ`spec`の中で定義したものだけを参照できます。
- **互換性のない変更：** `MobilityPool`の`ownershipDiscovery.allowEmptyAfter`を削除しました。残っている設定は読み込みエラーになります。
- オンプレミスの`MobilityPool`で、セグメントに端末が見つからないだけのときは`Pending`と表示しなくなりました。プールは`Ready`とし、検出の状況は`discoveryPhase: NoClients`と理由で別に示します。`Pending`は、端末の監視が動いていない、起動中である、または見つけた端末の所有を自機に決められていないことを表します。オンプレミスの検出では`discoveryCompletedAt`を`discoveryLastObservedAt`に置き換え、`discoveryFreshUntil`を削除しました。

## v20261225.0727

- DHCPv6-PDクライアントが保存済みの有効なリースで起動したとき、その状態をすぐに読み取るようにしました。起動の完了を知らせるイベントを状態の取得側が購読しておらず、VRRPの引き継ぎで、次の定期取得まで最長で数秒`Pending`のままになっていました。

## v20261224.1748

- Debianパッケージの更新で、展開の前にrouterdと補助サービスを止めなくなりました。ファイルを置き換えた後、routerdを再起動し、古いバイナリのまま動いている補助サービスを1つずつ再起動します。古い版へ戻すときと削除のときは、これまで通り先にすべて止めます。この版への更新では前の版の停止処理が動くため、途切れが短くなるのは次の更新からです。
- 同じリソースの変化に反応するコントローラーを、1つずつ順番にではなく、独立して動かすようにしました。VRRPの引き継ぎで、相手機へのSSHによるDHCPリース同期など無関係な処理の完了を待たずにVIPを出します。
- リソースの`when`の条件が偽になったときの状態を、すべてのコントローラーではなく1か所だけで書き込むようにしました。VRRPの引き継ぎで、元の現用機が同じ状態を何度も書き直さなくなります。
- VRRPのコントローラーがkeepalivedの停止に気づいて再起動したとき、古いMASTERの役割を読み直さず、その回でdeferredのVIPを外すようにしました。keepalivedは停止時の通知を1秒で打ち切るため、MASTERでなくなった機体にVIPが付き直ることがありました。
- 2026年7月31日より前の版が残した静的VirtualAddressの状態を片付ける代替処理を削除しました。それ以降の版で1回きりの片付けは済んでいます。

## v20261223.0113

- **互換性のない変更：** `RouterdCluster` と `VXLANTunnel.spec.when` を削除しました。どちらかが残っている設定は読み込みエラーになります。通常のVXLAN、VRRPとVIP、DHCPリース同期、NAT44同期、SAMは維持します。(#1435)
- **互換性のない変更：** `FirewallRule.spec.port` を削除しました。`spec.destinationPorts` に書き換えてください。ポート条件が黙って失われないよう、旧項目は読み込みエラーにします。(#1457)
- **互換性のない変更：** `NAT44Rule` の `outboundInterface`・`sourceCIDRs`・`translation` 形式を削除しました。`type`、`egressInterface` または `egressPolicyRef`、`sourceRanges` を使ってください。旧形式は検証エラーになります。(#1457)
- **互換性のない変更：** `EgressRoutePolicy` の候補とターゲットから `routeTable` と `metric` を削除しました。`table` と `routeMetric` を使ってください。`routeTable` が残っていると検証エラーになります。`metric` が残っていても `routerd validate` は通りますが、値は無視され、経路のメトリックは50になります。(#1457)
- 実行時の動作に影響しなかった `ManagementAccess.spec.allowSourceCIDRs` と `FirewallPolicy.spec.sameRoleAccept` を削除しました。残っていても無視します。(#1457)
- `plan`・`check`・dry-run は適用コントローラーを起動しなくなりました。`check` と dry-run は生成した dnsmasq 設定を一時領域で検査します。dry-run が結果ファイルを書くのは `--status-file` を指定したときだけです。(#1434)
- フロー記録で、使わない conntrack 統計の取得と同じ明細の二重変換をやめました。通信終了の判定には引き続き全件のキーを使います。(#1452)
- DHCPv4・PPPoEの状態取得、イベント照合、CLIのKind別名、dnsmasq hosts生成、NAT44同期の準備を共通処理にまとめました。設定とCLIの別名は変わりません。(#1456)

## v20261203.0144

- proxy ARPの送信元アドレスをFIB経路の登録前に用意し、初回起動時にもアドレスを手で設定せずSAMが収束するようにしました。(#1433)

## v20261201.0619

- 実行時の動作に影響しない設定項目、無視されていたコマンドライン引数、未接続のDHCPv6 callback endpointを削除しました。DHCPで配布するDNS、リース由来DNSレコード、PDクライアント、現行のcontrol APIは維持します。
- BGP、イベント配送、デーモンクライアント、controller、renderer、状態出力から、未読の状態、未使用の上書き口、重複検証、テスト専用の入口を削除しました。
- 公開schemaのURLを維持しながら、同一内容のコピーを二重管理せず、`schemas/`の正本からWeb公開用ファイルを生成する構成にしました。
- 型付き検証後に重複していたSAM/FIB検査、未使用のSQLite immutable読取とデーモンのメタデータ、テスト専用の履歴上限変更、残っていた未使用のhelperとwrapperを削除しました。pool間の重複拒否、live WAL読取、BGP unit経路、固定20件のエラー履歴は維持します。
- 残っていた未使用のログprune入口、getter、リソース参照adapter、テスト専用の互換wrapperを削除しました。トランザクション内の保持期間処理、DHCPv6再送とPD期限処理、SAM/FIBポリシーの動作は維持します。
- DNSリゾルバーのsystemd unit生成とHybridRouteのreconcileから、使われていない設定の正規化処理とcontext引数を削除しました。実行時検証、daemon再読込時の正規化、HybridRouteのstatus計算、`--once`の動作は維持します。

## v20261130.0108

- 未使用の旧設定再読込・DB API、到達不能な状態コピーとcallback分岐、取り残された補助関数、目的を検証していないテスト、空のテストファイル、未使用のCI出力を削除しました。現行の設定再読込、バックアップ、TrafficFlow同期、OS別snapshot、文書パス除外は維持します。

## v20261127.1753

- 未使用の周期適用オプション、DNSリゾルバーとRA observerの重複した状態・イベント履歴、DHCP relayのソケット／API直送経路、旧in-process healthcheck runner、独立DPI classifierと組み込み分類器を削除しました。デーモンの現在状態、DHCP通知の永続キュー、独立healthcheck unit、ndpi-agentへの直接分類は維持します。

## v20261127.1548

- DNSリゾルバーは、リスナーの異常終了と応答の送信失敗をエラーとして扱います。キャッシュのロックを保持したままイベントを記録せず、上流DNSサーバーの正常・停止イベントは状態が変わったときだけ記録します。

## v20261126.1233

- DHCPリース削除後も固定予約名の正引き・逆引きができるようにしました。

## v20261119.1122

- DNSキャッシュ応答に残りのTTLを返し、BGP同期のローカルIPv4アドレス取得を1回にまとめました。接続履歴では明細の抽出対象から外れた生存接続を維持します。通常版debの圧縮をxzに変更しました。

## v20261118.1332

- 動的BGPピアの条件判定、Kindの解決、ログの表示・保持先を修正。診断は状態DBを読み取り専用で開く。イベント履歴、定期観測、配布工程を整理し、Web Consoleのビルドをesbuildに変更。

## v20261117.0407

- 本体 unit の所有者を Debian パッケージに一本化し、クライアントの自前監視をサービス操作へ置き換えました。生成 unit の権限を固定し、DHCP fingerprint watcher を dnsmasq に連動させ、routerd サービスを `routerd.slice` にまとめました。`render systemd-service` は廃止し、本体の Telemetry 変更は再起動で反映します。削除時も drop-in と永続データを保持します。

## v20261117.0008

- systemdに存在しないrouterd補助ユニットの情報が残っていると、Debianパッケージの更新・再インストールが失敗する不具合を修正しました。

## v20261116.2323

- Linuxの導入と更新をDebianパッケージに一本化し、既存設定を維持したまま、パッケージ導入時にサービスの停止と起動を管理するようにしました。

## v20261115.1721

- ブラウザーのコンフィグ作成ツールを削除し、全リソース種類のYAML定義を含むMarkdown文書へ切り替えました。

## v20261114.0631

### Fixed

- IPIPのIPv4アドレス一覧が空の場合は未設定として扱い、初回起動時に設定を進められるよう修正しました。
- Live ISOに既存のcasper `noprompt` を指定し、再起動時のメディア取り外し確認による入力待ちをなくしました。

## v20261114.0607

### Changed

- 型付き設定参照、SQLite保存層、状態遷移、イベント処理、MTU選択、SAM入力復号、Linux IPIP観測を簡略化し、未使用の互換経路とテスト専用コードを削除しました。
- PDリースを単一の正本へ集約し、保存項目の定義を一本化しました。識別情報、期限、旧prefixは維持します。

### Fixed

- daemon再起動後に、一致する適用済み設定の世代表示を復元するよう修正しました。
- 設定変更時に旧EventRuleの保留タイマーを停止し、設定保存成功後に古いstatusを整理するよう修正しました。

[Release history](https://github.com/imksoo/routerd/releases)
