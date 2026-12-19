# 024 · Active Directory, LDAP and local groups

Beads `self-hosted-1h1.24` · P1 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

An administrator connects a domain or manages users locally.

## Requirements

- **FR-01.** Support local, active-directory and hybrid modes. Configure verified LDAPS or StartTLS, base DN, filters, synchronization interval, cycle-safe nested groups and stable source identifiers.
- **FR-02.** Make AD read-only by default. Use a separate delegated connector for creation, editing and membership changes in permitted OUs and groups. Exclude privileged domain groups and prevent escalation through nesting.

## Acceptance criteria and edge cases

Matching email addresses from two sources never merge identities. Synchronization recognizes removed memberships. A failed LDAP connection cannot erase the directory.

## Dependencies

[020](../020-sso/spec.md).
