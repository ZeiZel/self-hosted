# 052 · Migrate the remaining registry to the shared catalog format

Beads `self-hosted-1h1.52` · P2 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

A maintainer manages built-in and third-party applications through the same controls.

## Requirements

- **FR-01.** Complete metadata and bindings for every built-in service, including Ghost, Rybbit, Supabase, Pangolin, Redis, PostgreSQL, MongoDB, MySQL, RabbitMQ and ClickHouse. Compare actual environment references, endpoints, SSO, backups and licenses with declared needs.
- **FR-02.** Map each old ID to its new package and instance. Coordinate with self-hosted-14r.2 and self-hosted-vmo. Retire the legacy adapter only after achieving compatibility and obtaining a separate decision.

## Acceptance criteria and edge cases

Every legacy ID survives or has an explicit migration. Ghost selects MySQL and Rybbit selects ClickHouse. Supabase remains optional. A missing manifest never triggers uninstall.

## Dependencies

[013](../013-scaffold/spec.md), [019](../019-wizard/spec.md), [030](../030-cloudbeaver/spec.md), [031](../031-mesh/spec.md), [040](../040-plane/spec.md), [044](../044-automation/spec.md), [048](../048-collaboration/spec.md).
