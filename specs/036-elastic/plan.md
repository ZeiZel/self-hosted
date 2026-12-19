# Implementation plan 036 · Independent ELK deployment and hybrid logging

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `kubernetes/apps/services.yaml` · `kubernetes/charts/logging` · `kubernetes/releases`. Some modules may be new.

**Prerequisites** — [010](../010-deploy-plan/spec.md).

## Implementation sequence

1. Separate the logging and monitoring releases.
2. Describe event sources and destinations for both stacks.
3. Show duplicate ingestion volume and retention periods before enabling hybrid mode.

## Compatibility and rollout

Enable the feature through the selected profile. Report unsupported capabilities before changing infrastructure. Preserve data when reverting configuration.
