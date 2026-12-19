# Implementation plan 026 · AD and access management interfaces

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `plugins/headlamp/access` · `cli/internal/commands` · `cli/internal/tui`. Some modules may be new.

**Prerequisites** — [022](../022-headlamp/spec.md), [025](../025-access/spec.md).

## Implementation sequence

1. Add user and group search with individual access details.
2. Give each matrix cell its own resource scope.
3. Show a preview before submitting bulk updates.

## Compatibility and rollout

Roll out one access boundary at a time. Keep an audited emergency access path. If an identity provider fails, deny new grants and restore the last approved policy without reactivating revoked credentials.
