# Implementation plan 047 · Connect GitLab, Plane, AFFiNE and n8n to MCP and AI

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `cli/internal/integrations` · `kubernetes/catalog` · `plugins/headlamp`. Some modules may be new.

**Prerequisites** — [040](../040-plane/spec.md), [044](../044-automation/spec.md), [045](../045-models/spec.md), [046](../046-mcp/spec.md).

## Implementation sequence

1. Map versions, protocols and editions for all four services.
2. Filter tools by the current user's permissions at each step.
3. Explain skipped steps without disclosing protected content.

## Compatibility and rollout

Roll out one access boundary at a time. Keep an audited emergency access path. If an identity provider fails, deny new grants and restore the last approved policy without reactivating revoked credentials.
