# Implementation plan 005 · Dependency resolution and on-demand databases

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `cli/internal/dependencies` · `kubernetes/apps` · `ansible/roles/infrastructure/tasks/databases.yml`. Some modules may be new.

**Prerequisites** — [002](../002-manifest/spec.md), [003](../003-instances/spec.md).

## Implementation sequence

1. Represent releases and capabilities as distinct node types.
2. Resolve transitive dependencies and trace missing providers back to their consumers.
3. List shared consumers and unused resources without deleting anything.

## Compatibility and rollout

Parse and validate the candidate before writing. Commit changes atomically. On conflict, leave the current catalog, lockfile and user settings intact.
