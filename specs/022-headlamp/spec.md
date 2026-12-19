# 022 · Headlamp and the Selfhost plugin

Beads `self-hosted-1h1.22` · P1 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

An operator manages applications in a browser with personal credentials.

## Requirements

- **FR-01.** Integrate Headlamp with Authentik and individual Kubernetes RBAC. Expose the catalog, inventory, forms, diff, restart, scaling, memory, placement, updates, backup, rollback and links to logs and profiles.
- **FR-02.** Register Access, VPN, AI, CI and Cost panels by capability. Route persistent changes through the Selfhost API. Inventory the Devtron features in use before retiring it.

## Acceptance criteria and edge cases

Viewers cannot change memory. Operators see the scope, result and Git revision of each change. An unavailable backend affects only its panel.

## Dependencies

[017](../017-autoconfig/spec.md), [021](../021-api/spec.md).
