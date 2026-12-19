# 007 · Secret management and migration to OpenBao

Beads `self-hosted-1h1.7` · P0 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

An administrator deploys the platform without storing plaintext credentials in Git.

## Requirements

- **FR-01.** Remove _all_plain.yaml, the vault.yml.bak backup and built-in passwords from the active workflow. Bootstrap with SOPS and age or Ansible Vault. Document how owners inventory, revoke and reissue exposed credentials.
- **FR-02.** Configure OpenBao with Raft, auditing, Kubernetes auth, scoped policies and agent injection. Support external Vault. Back up mounts and roles securely and review permissions before migration. Never rewrite history or revoke live keys automatically.

## Acceptance criteria and edge cases

A missing secretRef stops startup without revealing the value. New workloads do not create Secrets from Helm values. Migration works without Consul registration. The plan identifies credentials that owners must rotate externally.

## Dependencies

No prerequisites.
