# 021 · Shared Selfhost API and operation policies

Beads `self-hosted-1h1.21` · P1 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

Operators perform the same actions from the CLI and Headlamp.

## Requirements

- **FR-01.** Provide Go API v1 for the catalog, settings, plans, operations, observed state and audits. Separate the read-only observation adapter from the Ansible executor. Move existing direct kubectl calls out of CLI and TUI commands.
- **FR-02.** Authorize the actor, scope, instance and action. Check the plan digest, idempotency key and revision. Audit and lock each instance during execution. Limit Telegram to notifications.

## Acceptance criteria and edge cases

Two identical restart requests produce one operation. An expired diff requires a new plan. Direct API calls cannot reach an unauthorized namespace.

## Dependencies

[010](../010-deploy-plan/spec.md), [020](../020-sso/spec.md).
