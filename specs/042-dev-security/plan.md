# Implementation plan 042 · SonarQube Community Build, Dependency-Track and DefectDojo

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `kubernetes/catalog` · `.gitlab/ci` · `kubernetes/apps`. Some modules may be new.

**Prerequisites** — [009](../009-policies/spec.md), [039](../039-runners/spec.md).

## Implementation sequence

1. Define three independent CI templates and report formats.
2. Bind results to the SHA, repository and stable finding ID.
3. Distinguish skipped, failed and completed analyses.

## Compatibility and rollout

Enable the feature through the selected profile. Report unsupported capabilities before changing infrastructure. Preserve data when reverting configuration.
