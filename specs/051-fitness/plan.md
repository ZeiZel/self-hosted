# Implementation plan 051 · SparkyFitness for noncommercial use

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `kubernetes/catalog/sparkyfitness` · `kubernetes/charts/sparkyfitness` · `kubernetes/apps`. Some modules may be new.

**Prerequisites** — [049](../049-home/spec.md).

## Implementation sequence

1. Record the license source and intended use in the catalog.
2. Separate household permissions, health records and credentials for external integrations.
3. Reject automatic inclusion when a license conflicts with the selected profile.

## Compatibility and rollout

Enable the feature through the selected profile. Report unsupported capabilities before changing infrastructure. Preserve data when reverting configuration.
