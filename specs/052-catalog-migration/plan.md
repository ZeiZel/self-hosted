# Implementation plan 052 · Migrate the remaining registry to the shared catalog format

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `kubernetes/apps` · `kubernetes/catalog` · `kubernetes/releases` · `ansible/roles/infrastructure`. Some modules may be new.

**Prerequisites** — [013](../013-scaffold/spec.md), [019](../019-wizard/spec.md), [030](../030-cloudbeaver/spec.md), [031](../031-mesh/spec.md), [040](../040-plane/spec.md), [044](../044-automation/spec.md), [048](../048-collaboration/spec.md).

## Implementation sequence

1. Map old identifiers to packages.
2. Reconcile the dependency graph with application references and the migration log.
3. Retain explicit exceptions and a list of instances still awaiting migration.

## Compatibility and rollout

Bind the plan to an environment and Git revision. Record the last completed step so a retry cannot repeat irreversible work. Restore the previous lockfile only when the data format remains compatible.
