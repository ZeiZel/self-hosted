# Implementation plan 015 · Machine inventory and node pools

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `ansible/roles` · `cli/internal/db/machines.go` · `cli/internal/commands/balance.go`. Some modules may be new.

**Prerequisites** — [003](../003-instances/spec.md).

## Implementation sequence

1. Version inventory snapshots and timestamp observations.
2. Match machines to nodes using stable identifiers beyond IP addresses.
3. Prevent placement on missing or incompatible pools.

## Compatibility and rollout

Enable the feature through the selected profile. Report unsupported capabilities before changing infrastructure. Preserve data when reverting configuration.
