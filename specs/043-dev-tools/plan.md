# Implementation plan 043 · Flipt and Hoppscotch

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `kubernetes/catalog` · `kubernetes/apps` · `kubernetes/releases`. Some modules may be new.

**Prerequisites** — [006](../006-profiles/spec.md), [038](../038-gitlab/spec.md).

## Implementation sequence

1. Record editions and license categories.
2. Separate flag changes and SDK reads by environment.
3. Isolate private endpoints and sensitive collection data.

## Compatibility and rollout

Enable the feature through the selected profile. Report unsupported capabilities before changing infrastructure. Preserve data when reverting configuration.
