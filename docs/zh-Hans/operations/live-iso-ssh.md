---
title: Live ISO 的 SSH 远程管理
---

# Live ISO 的 SSH 远程管理

## ubuntu 的登录公钥

Live ISO 启动时会启动 sshd。在 ROUTERD_CONFIG 的 router.yaml 中，每项填写一个不带选项的 OpenSSH 公钥，不支持证书。请替换下例中的占位符。每次启动后，routerd 仅为 ubuntu 恢复这些公钥。删除列表后，下次应用配置时会删除受管公钥，不影响用户的 authorized_keys 和 cloud-init 的 root 密钥。其他文件中的相同公钥仍然有效。需要包含 routerd 的 sshd 配置片段的 ISO。

```yaml
spec:
  sshAuthorizedKeys:
    - "ssh-ed25519 <base64> operator"
```

## 固定主机密钥

在 `spec.sshHostKeys` 列表中通过 `privateKey` 指定未加密的 Ed25519、RSA 或 ECDSA 私钥，每种类型最多一个。routerd 更新对应的 `/etc/ssh/ssh_host_ed25519_key`、`ssh_host_rsa_key` 或 `ssh_host_ecdsa_key` 及其公钥，验证 sshd 配置后仅在需要时重新加载服务。失败会报告并重试。未指定的密钥不受影响；删除配置不会删除已安装的密钥。全部省略时保持启动时生成密钥的行为。

应用前会暂时使用启动时生成的密钥。私钥保存在配置和版本历史中。配置者应在 routerd 读取之前保护输入文件和配置磁盘，并限制备份访问。无论是否配置主机密钥，routerd 始终以 `0600` 保存配置文件，并在以写入方式打开状态数据库时，将数据库及现有 WAL 等文件的权限设为 `0600`。新建或重新生成的数据库及 WAL 等文件也使用 `0600`。WebConsole 配置视图会隐藏私钥。
