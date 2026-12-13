# 高可用性

`RouterdCluster` は、軽量なファイルベースのリースで、レンダラーと適用処理の動作を制御します。VIP の所有権とは分離しています。VIP をどのルーターが持つかは keepalived または CARP が決め、routerd はリースによって、ホスト設定を変更してよいノードを決めます。

リーダーは `spec.leasePath` を排他ロックし、`spec.leaseTTL` が切れる前にリースを更新します。コントローラーの世代が替わるたびにリースを判定します。判定結果を保存できない場合は、取得したロックを解放し、その世代の起動を中止します。

待機系の `serve` はローカル状態の観測を続けます。dnsmasq は一時ディレクトリで検査し、稼働用のファイアウォール、NAT、経路 MTU の設定ファイルは変更しません。SSH ホスト鍵の更新、ログの保存期間に基づく削除、SAM 登録、モビリティの変更、プロバイダー操作は行いません。サービス制御では、routerd が管理するローカルの DHCP・PPPoE クライアントと RA・ARP 監視を停止します。昇格後は新しい世代で通常の適用を再開します。

待機系の単発 `apply` は計画を作成し、クラスターの状態を記録して、ホストへの適用を省きます。NAT44 のイベントストリーム同期は常駐する `serve` でのみ実行します。

設定例:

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

同一ホスト上で routerd プロセスを 1 つだけにしたい場合は、ローカルパスで十分です。複数ホストの間で 1 つの適用ノードを選びたい場合は、共有ファイルシステム上のパスを使います。ファイルシステムは advisory lock が正しく動作する必要があります。動作しない場合は、このリソースはステータスの記録だけに使い、実際の apply サービスは 1 台のノードだけで有効にしてください。

ステータスのフィールド:

| フィールド | 意味 |
| --- | --- |
| `phase` | `Leader` または `Standby` |
| `identity` | ローカルの routerd 識別情報（デフォルトはホスト名） |
| `holder` | 現在のリース保持者 |
| `expiresAt` | リースの有効期限 |
| `leasePath` | リースファイルのパス |

最小構成は `examples/ha-2-node.yaml` にあります。
