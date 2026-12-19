# Implementation plan 016 · Per-service memory and CPU accounting

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `cli/internal/cluster` · `cli/internal/balance` · `cli/internal/commands` · `ansible/roles/infrastructure`. Some modules may be new.

**Prerequisites** — [005](../005-resolver/spec.md), [015](../015-inventory/spec.md).

## Implementation sequence

1. Normalize Kubernetes quantities and display units.
2. Aggregate by owner and release while retaining container details.
3. Explain node shortfalls, temporary peaks and unknown limits.

## Compatibility and rollout

Enable the feature through the selected profile. Report unsupported capabilities before changing infrastructure. Preserve data when reverting configuration.
