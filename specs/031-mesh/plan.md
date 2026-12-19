# Implementation plan 031 · Replace Consul with CoreDNS and optional Istio Ambient

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `ansible/roles/infrastructure/tasks/base.yml` · `kubernetes/charts` · `kubernetes/apps`. Some modules may be new.

**Prerequisites** — [007](../007-secrets/spec.md), [008](../008-isolation/spec.md), [010](../010-deploy-plan/spec.md).

## Implementation sequence

1. Inventory all Consul registration and startup dependencies.
2. Move discovery to Services and specify when ztunnel or a waypoint is needed.
3. Expose per-namespace enrollment and a Kiali traffic map.

## Compatibility and rollout

Bind the plan to an environment and Git revision. Record the last completed step so a retry cannot repeat irreversible work. Restore the previous lockfile only when the data format remains compatible.
