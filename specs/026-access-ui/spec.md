# 026 · AD and access management interfaces

Beads `self-hosted-1h1.26` · P1 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

An administrator edits groups and roles through Headlamp, CLI or TUI.

## Requirements

- **FR-01.** Provide Users, Groups, AD/LDAP, Roles, Permissions Matrix, Service Accounts, Database, MCP, Requests, Sessions and Audit. Show source, MFA, department, memberships and effective rights on the user page.
- **FR-02.** Use a shared API for access users, groups, ad test/status/sync, matrix, effective, sessions and audit. Preview affected users, conflicts and expiry before bulk changes. Mark unavailable AD writes as read-only.

## Acceptance criteria and edge cases

Backend membership grants a role only in Alpha. UI and CLI show the same source. The server rejects membership changes outside the delegated OU.

## Dependencies

[022](../022-headlamp/spec.md), [025](../025-access/spec.md).
