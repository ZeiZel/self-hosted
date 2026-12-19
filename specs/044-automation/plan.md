# Implementation plan 044 · Retire OpenClaw and configure n8n and Kestra

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `kubernetes/apps/ai.yaml` · `kubernetes/apps/_others.yaml` · `kubernetes/charts/n8n` · `kubernetes/releases/kestra.yaml.gotmpl`. Some modules may be new.

**Prerequisites** — [020](../020-sso/spec.md), [028](../028-redis/spec.md).

## Implementation sequence

1. Inventory remaining OpenClaw references and data.
2. Bind n8n dependencies to execution mode and worker pool size.
3. Separate trigger, executor and workflow credential permissions.

## Compatibility and rollout

Bind the plan to an environment and Git revision. Record the last completed step so a retry cannot repeat irreversible work. Restore the previous lockfile only when the data format remains compatible.
