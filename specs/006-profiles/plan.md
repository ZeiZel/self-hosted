# Implementation plan 006 · Installation profiles and license catalog

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `cli/internal/planner` · `kubernetes/catalog` · `kubernetes/envs`. Some modules may be new.

**Prerequisites** — [004](../004-settings/spec.md), [005](../005-resolver/spec.md).

## Implementation sequence

1. Separate the package set from availability and security policies.
2. Apply additions and exclusions before computing mandatory dependencies.
3. Explain why each package was included and identify the edition license.

## Compatibility and rollout

Parse and validate the candidate before writing. Commit changes atomically. On conflict, leave the current catalog, lockfile and user settings intact.
