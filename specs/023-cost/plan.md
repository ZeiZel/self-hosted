# Implementation plan 023 · OpenCost, VPA and Goldilocks in Headlamp

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `plugins/headlamp` · `kubernetes/apps` · `cli/internal/planner`. Some modules may be new.

**Prerequisites** — [022](../022-headlamp/spec.md), [035](../035-grafana/spec.md).

## Implementation sequence

1. Match costs to release labels, namespaces and time windows.
2. Model local rates and aggregation intervals.
3. Send recommendations to the planner with source measurements and a workload reference.

## Compatibility and rollout

Enable the feature through the selected profile. Report unsupported capabilities before changing infrastructure. Preserve data when reverting configuration.
