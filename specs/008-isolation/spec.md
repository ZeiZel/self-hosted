# 008 · Namespace isolation, RBAC and network policies

Beads `self-hosted-1h1.8` · P0 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

An administrator restricts connections to the services each workload needs.

## Requirements

- **FR-01.** Separate identity, secrets, management, observability, security, ci, workspaces, egress, storage, backup, ai, db and application zones. Migrate DNS, Gateway routes, PVCs and roles one zone at a time with a rollback path.
- **FR-02.** Use kubernetes.io/metadata.name in namespace selectors instead of name or namespace.type. Remove broad allowDB and shared grants. Apply default deny, explicit CoreDNS access and namespace, pod and port constraints in both directions. Avoid unnecessary service account tokens.

## Acceptance criteria and edge cases

A PostgreSQL client can use DNS and its assigned database port without reaching Redis or another database. Explicit rules preserve ingress, monitoring and secret delivery.

## Dependencies

No prerequisites.
