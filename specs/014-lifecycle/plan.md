# Implementation plan 014 · Release lifecycle management

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `cli/internal/lifecycle` · `cli/internal/commands` · `ansible/roles/infrastructure`. Some modules may be new.

**Prerequisites** — [010](../010-deploy-plan/spec.md), [012](../012-import/spec.md).

## Implementation sequence

1. Define distinct stop and removal state transitions.
2. Identify blocking consumers and data retention before execution.
3. Store the previous scaling configuration separately from the live pod count.

## Compatibility and rollout

Bind the plan to an environment and Git revision. Record the last completed step so a retry cannot repeat irreversible work. Restore the previous lockfile only when the data format remains compatible.
