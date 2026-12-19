# 050 · Sure for personal budgeting

Beads `self-hosted-1h1.50` · P2 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

A household member accesses personal finances through Authentik.

## Requirements

- **FR-01.** Package Sure under AGPLv3 with OIDC, group-restricted registration and the database and background services required by the selected version. Enable budgets, transactions and reports without demo data.
- **FR-02.** Isolate users and households. Protect backups and omit amounts and payment details from logs. Keep external AI, MCP and banking integrations off until explicitly authorized.

## Acceptance criteria and edge cases

An unrelated user cannot see the household budget. Choosing Sure does not install Actual Budget. Basic financial operations work without external AI.

## Dependencies

[049](../049-home/spec.md).
