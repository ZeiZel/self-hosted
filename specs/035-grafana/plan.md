# Implementation plan 035 · Independent Grafana Stack and continuous profiling

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `kubernetes/charts/monitoring` · `kubernetes/releases` · `kubernetes/apps`. Some modules may be new.

**Prerequisites** — [010](../010-deploy-plan/spec.md).

## Implementation sequence

1. Define separate controls for metrics, profiles and logs.
2. Assign a single collector per stream and consistent navigation labels.
3. Keep minimal metrics available with dashboards disabled.

## Compatibility and rollout

Enable the feature through the selected profile. Report unsupported capabilities before changing infrastructure. Preserve data when reverting configuration.
