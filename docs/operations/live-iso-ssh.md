---
title: SSH remote management on the live ISO
---

# SSH remote management on the live ISO

## Login keys for ubuntu

The Live ISO starts sshd at boot. Add one plain OpenSSH public key per entry (no options or certificates) to router.yaml on ROUTERD_CONFIG. Replace the placeholder below. After each boot, routerd restores access for ubuntu only. Removing the list revokes these keys on reconciliation, not copies in other files. The user’s authorized_keys and cloud-init root keys are independent. This requires an ISO with the routerd sshd drop-in.

```yaml
spec:
  sshAuthorizedKeys:
    - "ssh-ed25519 <base64> operator"
```

## Fixed host keys

Set `spec.sshHostKeys` to a list of `privateKey` values containing unencrypted Ed25519, RSA or ECDSA private keys. Only one key of each type is allowed. Routerd updates the corresponding `/etc/ssh/ssh_host_ed25519_key`, `ssh_host_rsa_key` or `ssh_host_ecdsa_key` and public key, checks the sshd configuration and reloads the service only when needed. Failures are reported and retried. Other key types are untouched; removing a setting does not erase installed keys. Omitting all keys preserves boot-time generation.

Temporary keys are presented before application. Private keys are stored in configuration and generation history. The operator must secure the input file and config disk before routerd reads them and restrict access to backups. Regardless of whether host keys are configured, routerd always saves configuration files with mode `0600` and sets the state database and existing WAL and related files to mode `0600` when opening the database for writing. Newly created or regenerated database, WAL and related files also use mode `0600`. WebConsole configuration views redact private keys.
