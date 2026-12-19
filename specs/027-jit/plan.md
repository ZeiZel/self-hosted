# Implementation plan 027 · Temporary access, audit and revocation

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `cli/internal/access` · `cli/internal/api` · `cli/internal/telegram`. Some modules may be new.

**Prerequisites** — [025](../025-access/spec.md).

## Implementation sequence

1. Persist the request, approvers and absolute expiration time.
2. Make revocation repeatable when individual connectors are unavailable.
3. Report offboarding progress per provider.

## Compatibility and rollout

Roll out one access boundary at a time. Keep an audited emergency access path. If an identity provider fails, deny new grants and restore the last approved policy without reactivating revoked credentials.
