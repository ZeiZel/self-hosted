# 027 · Temporary access, audit and revocation

Beads `self-hosted-1h1.27` · P1 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

An employee requests production access for a limited time.

## Requirements

- **FR-01.** Record a reason, resource, role, TTL and approvers. Prevent self-approval. Track temporary grants independently of permanent roles. Notify owners and log decisions.
- **FR-02.** Synchronize onboarding and offboarding across supported services. Revoke sessions, OAuth grants, MCP keys, database rights and GitLab access. Retry unavailable targets and show residual risk. Exclude secrets from audit records.

## Acceptance criteria and edge cases

Two-hour read-only access expires even after an API restart. Account suspension immediately prevents new requests. A failed provider leaves revocation incomplete.

## Dependencies

[025](../025-access/spec.md).
