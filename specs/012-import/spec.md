# 012 · Safe import of third-party charts

Beads `self-hosted-1h1.12` · P0 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

A user assesses package risks before registration.

## Requirements

- **FR-01.** Implement apps add, import, inspect and validate. Read Chart.yaml, values, schema and lockfile. Render in isolation with resource limits and no live secrets. Never execute supplied .gotmpl files, plugins, shell commands, playbooks or hooks.
- **FR-02.** Report workloads, images, resources, PVCs, ports, RBAC, CRDs, hooks, conflicts and missing probes, NetworkPolicy or ServiceMonitor. Separate blockers from risks needing approval. Treat inferred dependencies as suggestions.

## Acceptance criteria and edge cases

An untrusted chart requesting hostPath or cluster-wide privileges cannot install. A valid chart remains unchanged and receives a separate descriptor. Import creates no release.

## Dependencies

[009](../009-policies/spec.md), [011](../011-sources/spec.md).
