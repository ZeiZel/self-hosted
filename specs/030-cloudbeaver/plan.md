# Implementation plan 030 · Replace Bytebase with CloudBeaver Community

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `kubernetes/apps/storage.yaml` · `kubernetes/charts/cloudbeaver` · `cli/internal/access`. Some modules may be new.

**Prerequisites** — [010](../010-deploy-plan/spec.md), [025](../025-access/spec.md).

## Implementation sequence

1. List required drivers and edition limitations.
2. Bind proxy users and teams to verified Authentik headers.
3. Distinguish SQL privileges from permission to view a connection.

## Compatibility and rollout

Roll out one access boundary at a time. Keep an audited emergency access path. If an identity provider fails, deny new grants and restore the last approved policy without reactivating revoked credentials.
