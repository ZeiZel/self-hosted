# Implementation plan 028 · Migrate Valkey consumers to Redis 8

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `kubernetes/apps/storage.yaml` · `kubernetes/releases` · `kubernetes/charts` · `ansible/roles/infrastructure`. Some modules may be new.

**Prerequisites** — [005](../005-resolver/spec.md), [007](../007-secrets/spec.md), [010](../010-deploy-plan/spec.md).

## Implementation sequence

1. Inventory client versions and persistence requirements.
2. Assign consumers to instances with separate ACLs and explicit endpoints.
3. Retain old connection references until each consumer switches.

## Compatibility and rollout

Bind the plan to an environment and Git revision. Record the last completed step so a retry cannot repeat irreversible work. Restore the previous lockfile only when the data format remains compatible.
