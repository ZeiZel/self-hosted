# 014 · Release lifecycle management

Beads `self-hosted-1h1.14` · P1 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

An operator starts, upgrades and removes instances independently.

## Requirements

- **FR-01.** Separate services install, status, configure, scale, restart, stop, start, diff, dependencies, update, rollback, backup, restore and uninstall from apps remove. Remember replica counts, respect HPA ownership and reject unsupported actions explicitly.
- **FR-02.** Before removal, list consumers, PVCs, hooks and shared databases. A separate purge requires a backup and confirmation of the exact instance. Offer recovery instructions for irreversible data migrations.

## Acceptance criteria and edge cases

Stop preserves the release and start restores its scale. Packages with instances cannot be removed. Failed migrations preserve the original database and backup.

## Dependencies

[010](../010-deploy-plan/spec.md), [012](../012-import/spec.md).
