# Implementation plan 007 · Secret management and migration to OpenBao

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `kubernetes/.helmfile/environments.yaml.gotmpl` · `kubernetes/chart-base/templates/secrets.yaml` · `ansible/group_vars` · `kubernetes/charts/vault`. Some modules may be new.

**Prerequisites** — No prerequisites.

## Implementation sequence

1. Inventory secret references and owners without exposing values.
2. Separate bootstrap and runtime stores and access policies.
3. Document how to switch a consumer and retire its old credentials.

## Compatibility and rollout

Roll out one access boundary at a time. Keep an audited emergency access path. If an identity provider fails, deny new grants and restore the last approved policy without reactivating revoked credentials.
