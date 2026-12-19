# Implementation plan 033 · Backups, recovery and an independent copy

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `kubernetes/apps/backup.yaml` · `ansible/roles` · `cli/internal/lifecycle`. Some modules may be new.

**Prerequisites** — [010](../010-deploy-plan/spec.md), [029](../029-s3/spec.md).

## Implementation sequence

1. Assign one backup mechanism to each data type.
2. Bind each copy to its recovery objectives, retention and external storage.
3. Separate recovery reports from archive write results.

## Compatibility and rollout

Bind the plan to an environment and Git revision. Record the last completed step so a retry cannot repeat irreversible work. Restore the previous lockfile only when the data format remains compatible.
