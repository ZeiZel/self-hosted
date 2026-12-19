# Implementation plan 004 · Typed settings and Helm value bindings

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `cli/internal/settings` · `cli/internal/commands` · `kubernetes/catalog`. Some modules may be new.

**Prerequisites** — [002](../002-manifest/spec.md), [003](../003-instances/spec.md).

## Implementation sequence

1. Normalize quantities before applying JSON Pointer bindings.
2. Handle arrays and enumerations through typed fields without shell interpolation.
3. Report the failing path and show previous values only for public fields.

## Compatibility and rollout

Parse and validate the candidate before writing. Commit changes atomically. On conflict, leave the current catalog, lockfile and user settings intact.
