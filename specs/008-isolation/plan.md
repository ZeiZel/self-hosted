# Implementation plan 008 · Namespace isolation, RBAC and network policies

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `kubernetes/charts/namespaces` · `kubernetes/chart-base/templates` · `kubernetes/apps`. Some modules may be new.

**Prerequisites** — No prerequisites.

## Implementation sequence

1. Inventory namespace selectors and actual destination ports.
2. Generate matching ingress and egress rules and remove wider grants.
3. Identify lost routes and address changes before moving a namespace.

## Compatibility and rollout

Roll out one access boundary at a time. Keep an audited emergency access path. If an identity provider fails, deny new grants and restore the last approved policy without reactivating revoked credentials.
