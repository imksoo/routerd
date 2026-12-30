---
title: Live ISO 的 SSH 遠端管理
---

# Live ISO 的 SSH 遠端管理

## ubuntu 的登入公鑰

Live ISO 開機時會啟動 sshd。在 ROUTERD_CONFIG 的 router.yaml 中，每項填入一個不含選項的 OpenSSH 公鑰，不支援憑證。請替換下例中的預留文字。每次開機後，routerd 僅為 ubuntu 還原這些公鑰。移除清單後，下次套用設定時會移除受管公鑰，不影響使用者的 authorized_keys 和 cloud-init 的 root 金鑰。其他檔案中的相同公鑰仍然有效。需要包含 routerd 的 sshd 設定片段的 ISO。

```yaml
spec:
  sshAuthorizedKeys:
    - "ssh-ed25519 <base64> operator"
```

## 固定主機金鑰

在 `spec.sshHostKeys` 清單中以 `privateKey` 指定未加密的 Ed25519、RSA 或 ECDSA 私鑰，每種類型最多一個。routerd 更新對應的 `/etc/ssh/ssh_host_ed25519_key`、`ssh_host_rsa_key` 或 `ssh_host_ecdsa_key` 及其公鑰，驗證 sshd 設定後只在需要時重新載入服務。失敗會回報並重試。未指定的金鑰不受影響；移除設定不會刪除已安裝的金鑰。全部省略時維持開機時產生金鑰的行為。

套用前會暫時使用開機產生的金鑰。私鑰儲存在設定與版本歷史中。設定者應在 routerd 讀取之前保護輸入檔案與設定磁碟，並限制備份存取。無論是否設定主機金鑰，routerd 一律以 `0600` 儲存設定檔，並在以寫入方式開啟狀態資料庫時，將資料庫及現有 WAL 等檔案的權限設為 `0600`。新建或重新產生的資料庫及 WAL 等檔案也使用 `0600`。WebConsole 設定畫面會遮蔽私鑰。
