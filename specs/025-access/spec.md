# 025 · Roles, permission matrix and effective access

Beads `self-hosted-1h1.25` · P1 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

A project owner can explain why a user holds each permission.

## Requirements

- **FR-01.** Relate users, nested groups, logical roles, applications, projects, namespaces, databases, tools and expiry. Map roles to capabilities supported by the target service. Separate human and service accounts.
- **FR-02.** Return the inheritance chain, denials, time, source and differences from observed privileges. Scope Kubernetes RoleBindings to a namespace. Preview the effects of bulk changes.

## Acceptance criteria and edge cases

A user in two groups sees both grant paths. Removing one preserves the other valid assignment. Explicit denials take precedence. Unknown access is never reported as confirmed.

## Dependencies

[021](../021-api/spec.md), [024](../024-directory/spec.md).
