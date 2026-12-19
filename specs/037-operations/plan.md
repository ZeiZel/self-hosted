# Implementation plan 037 · Availability checks, event-driven scaling and device networking

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `kubernetes/catalog` · `kubernetes/apps` · `ansible/roles`. Some modules may be new.

**Prerequisites** — [010](../010-deploy-plan/spec.md), [020](../020-sso/spec.md).

## Implementation sequence

1. Define independent manifests and settings for each tool.
2. Limit controller and observer privileges to their assigned functions.
3. Name both conflicting policies when controllers compete for replicas.

## Compatibility and rollout

Enable the feature through the selected profile. Report unsupported capabilities before changing infrastructure. Preserve data when reverting configuration.
