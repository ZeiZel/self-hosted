# Implementation plan 017 · Automatic configuration, placement and optimization

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `cli/internal/planner` · `cli/internal/balance` · `cli/internal/settings`. Some modules may be new.

**Prerequisites** — [006](../006-profiles/spec.md), [016](../016-resources/spec.md).

## Implementation sequence

1. Rank feasible placements deterministically.
2. Model node failure and explicit field locks.
3. Explain each recommendation and quantify its expected impact.

## Compatibility and rollout

Enable the feature through the selected profile. Report unsupported capabilities before changing infrastructure. Preserve data when reverting configuration.
