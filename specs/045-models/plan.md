# Implementation plan 045 · LiteLLM and external inference nodes

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `kubernetes/catalog/litellm` · `cli/internal/access` · `cli/internal/api`. Some modules may be new.

**Prerequisites** — [025](../025-access/spec.md).

## Implementation sequence

1. Define permitted models and ownership for every endpoint.
2. Choose the route only after checking data classification and budget.
3. Meter usage without logging prompts or responses.

## Compatibility and rollout

Roll out one access boundary at a time. Keep an audited emergency access path. If an identity provider fails, deny new grants and restore the last approved policy without reactivating revoked credentials.
