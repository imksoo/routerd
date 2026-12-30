---
title: ライブ ISO での SSH リモート管理
---

# ライブ ISO での SSH リモート管理

## ubuntu のログイン用公開鍵

Live ISO は起動時に sshd を開始します。ROUTERD_CONFIG の router.yaml に、オプションや証明書を含まない OpenSSH 公開鍵を1項目に1本ずつ指定します。下記の例は実際の公開鍵に置き換えてください。起動のたびに routerd が ubuntu 専用の鍵を復元します。一覧を削除すると次の適用時に管理対象の鍵を削除します。ユーザーの authorized_keys や cloud-init で登録した root の鍵には影響せず、そちらに同じ鍵があれば引き続きログインできます。routerd 用の sshd 設定を含む ISO が必要です。

```yaml
spec:
  sshAuthorizedKeys:
    - "ssh-ed25519 <base64> operator"
```

## ホスト鍵の固定

`spec.sshHostKeys` にパスフレーズのない Ed25519、RSA、ECDSA 秘密鍵をそれぞれ `privateKey` として指定できます。同じ鍵種は複数指定できません。鍵種に応じて `/etc/ssh/ssh_host_ed25519_key`、`ssh_host_rsa_key`、`ssh_host_ecdsa_key` と公開鍵を更新し、sshd の設定を検証してからサービスを再読み込みします。変更がなければ再読み込みせず、失敗時は次の周期で再試行します。指定しない鍵種は変更せず、設定を削除しても適用済みの鍵は消去しません。全て省略した場合は起動時生成を維持します。

起動直後、適用前には一時的な鍵が提示されます。秘密鍵は構成ファイルと世代履歴に保存されます。設定者は routerd が読み取る前に、入力ファイルと config ディスクの権限を適切に設定し、バックアップへのアクセスも制限してください。routerd はホスト鍵の設定有無にかかわらず、構成ファイルを常に `0600` で保存し、書込用の状態データベースを開く際にDB本体と既存の WAL 等を `0600` にします。新規作成・再生成するDB本体や WAL 等も `0600` です。WebConsole の構成表示では秘密鍵を伏せます。

```yaml
spec:
  sshHostKeys:
    - privateKey: |
        -----BEGIN OPENSSH PRIVATE KEY-----
        （秘密鍵）
        -----END OPENSSH PRIVATE KEY-----
  resources: []
```
