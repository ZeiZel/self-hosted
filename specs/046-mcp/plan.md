# Implementation plan 046 · Personal MCP sessions through ContextForge

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `kubernetes/catalog/contextforge` · `cli/internal/access` · `cli/internal/api`. Some modules may be new.

**Prerequisites** — [025](../025-access/spec.md), [027](../027-jit/spec.md).

## Implementation sequence

1. Bind each grant to a stable identity and target audience.
2. Isolate virtual servers and stdio sessions.
3. Revoke tools and tokens when access expires.

## Compatibility and rollout

Roll out one access boundary at a time. Keep an audited emergency access path. If an identity provider fails, deny new grants and restore the last approved policy without reactivating revoked credentials.
