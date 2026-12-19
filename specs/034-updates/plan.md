# Implementation plan 034 · Renovate, maintenance windows and rollback

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `cli/internal/commands` · `kubernetes/catalog` · `.gitlab-ci.yml` · `ansible/roles`. Some modules may be new.

**Prerequisites** — [011](../011-sources/spec.md), [014](../014-lifecycle/spec.md), [033](../033-backup/spec.md), [039](../039-runners/spec.md).

## Implementation sequence

1. Separate detection, MR creation, automatic merge and deployment scheduling.
2. Set service-class policies with per-instance overrides.
3. Show deferral reasons, backup references and health results.

## Compatibility and rollout

Bind the plan to an environment and Git revision. Record the last completed step so a retry cannot repeat irreversible work. Restore the previous lockfile only when the data format remains compatible.
