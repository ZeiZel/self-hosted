# Implementation plan 002 · The selfhost.yaml format and integration levels

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `cli/internal/catalog` · `kubernetes/catalog`. Some modules may be new.

**Prerequisites** — [001](../001-catalog/spec.md).

## Implementation sequence

1. Define version and source descriptors and a capability table for each level.
2. Distinguish format errors from unavailable local paths.
3. Preserve the origin of a Basic chart in the generated candidate.

## Compatibility and rollout

Parse and validate the candidate before writing. Commit changes atomically. On conflict, leave the current catalog, lockfile and user settings intact.
