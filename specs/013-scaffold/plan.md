# Implementation plan 013 · Generate applications from images and publish to Harbor

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `cli/internal/application` · `kubernetes/chart-base` · `kubernetes/catalog`. Some modules may be new.

**Prerequisites** — [004](../004-settings/spec.md), [012](../012-import/spec.md).

## Implementation sequence

1. Pin a portable chart-base dependency.
2. Bind wizard inputs to workloads, routes, volumes and probes.
3. Keep packaging separate from index publication.

## Compatibility and rollout

Parse and validate the candidate before writing. Commit changes atomically. On conflict, leave the current catalog, lockfile and user settings intact.
