# Implementation plan 009 · Security profiles and mandatory delivery controls

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `kubernetes/charts` · `.github/workflows` · `cli/internal/security` · `ansible/roles/infrastructure`. Some modules may be new.

**Prerequisites** — [007](../007-secrets/spec.md), [008](../008-isolation/spec.md).

## Implementation sequence

1. Map rules to profiles and workload types.
2. Use the same rule identifiers in CI and admission reports.
3. Block new changes to affected objects when their exceptions expire.

## Compatibility and rollout

Roll out one access boundary at a time. Keep an audited emergency access path. If an identity provider fails, deny new grants and restore the last approved policy without reactivating revoked credentials.
