# Implementation plan 025 · Roles, permission matrix and effective access

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `cli/internal/access` · `cli/internal/api` · `kubernetes/catalog`. Some modules may be new.

**Prerequisites** — [021](../021-api/spec.md), [024](../024-directory/spec.md).

## Implementation sequence

1. Model each grant with a resource and action scope.
2. Compare computed assignments with provider-confirmed rights.
3. Display all independent grant paths and expired assignments.

## Compatibility and rollout

Roll out one access boundary at a time. Keep an audited emergency access path. If an identity provider fails, deny new grants and restore the last approved policy without reactivating revoked credentials.
