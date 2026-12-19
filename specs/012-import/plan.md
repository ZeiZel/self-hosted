# Implementation plan 012 · Safe import of third-party charts

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `cli/internal/application` · `cli/internal/security` · `ansible/roles/infrastructure`. Some modules may be new.

**Prerequisites** — [009](../009-policies/spec.md), [011](../011-sources/spec.md).

## Implementation sequence

1. Extract downloaded packages in isolated directories with strict limits.
2. Provide clean values and placeholder references to the isolated renderer.
3. Identify the resource type, name and available remedy for each risk.

## Compatibility and rollout

Parse and validate the candidate before writing. Commit changes atomically. On conflict, leave the current catalog, lockfile and user settings intact.
