# 046 · Personal MCP sessions through ContextForge

Beads `self-hosted-1h1.46` · P1 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

An IDE user connects to one MCP endpoint and sees only their authorized tools.

## Requirements

- **FR-01.** Prototype Apache-2.0 IBM ContextForge. Validate issuer, sub, audience, scopes and expiry. Delegate OAuth separately to each target and encrypt refresh tokens. Check email-based storage to prevent reassignment of grants.
- **FR-02.** Create isolated logical sessions per user and short-lived processes for stdio. Intersect service, user and policy permissions. Prohibit token passthrough, shared administrator fallback and disclosure of secrets to models.

## Acceptance criteria and edge cases

Matching email addresses from different issuers cannot share tools. Revocation prevents new calls. Confirm irreversible actions against their exact arguments.

## Dependencies

[025](../025-access/spec.md), [027](../027-jit/spec.md).
