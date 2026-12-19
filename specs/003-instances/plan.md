# Implementation plan 003 · Instances and desired state in Git

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `cli/internal/db` · `cli/internal/commands/services.go` · `kubernetes/envs`. Some modules may be new.

**Prerequisites** — [001](../001-catalog/spec.md).

## Implementation sequence

1. Define files per environment and a unique composite key.
2. Compare names, versions and enabled flags before the first write.
3. Show deployment drift separately from local edits.

## Compatibility and rollout

Parse and validate the candidate before writing. Commit changes atomically. On conflict, leave the current catalog, lockfile and user settings intact.
