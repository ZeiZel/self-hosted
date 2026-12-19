# Implementation plan 029 · Replace MinIO with SeaweedFS or external S3

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `kubernetes/apps/storage.yaml` · `kubernetes/releases` · `ansible/roles/infrastructure`. Some modules may be new.

**Prerequisites** — [005](../005-resolver/spec.md), [007](../007-secrets/spec.md), [010](../010-deploy-plan/spec.md).

## Implementation sequence

1. Describe volume and metadata placement per mode.
2. Assign per-consumer bucket policies and credentials.
3. Produce a transfer report and define when writes can return to the original store.

## Compatibility and rollout

Bind the plan to an environment and Git revision. Record the last completed step so a retry cannot repeat irreversible work. Restore the previous lockfile only when the data format remains compatible.
