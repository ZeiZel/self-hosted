# Implementation plan 040 · Plane CE and automatic GitLab work item links

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `kubernetes/catalog/plane` · `cli/internal/integrations` · `ansible/roles/apps`. Some modules may be new.

**Prerequisites** — [038](../038-gitlab/spec.md), [039](../039-runners/spec.md).

## Implementation sequence

1. Map each project ID to a workspace and permitted issue prefix.
2. Store delivery keys and merge request state for idempotent transitions.
3. Document project cutover and archival of previous systems.

## Compatibility and rollout

Bind the plan to an environment and Git revision. Record the last completed step so a retry cannot repeat irreversible work. Restore the previous lockfile only when the data format remains compatible.
