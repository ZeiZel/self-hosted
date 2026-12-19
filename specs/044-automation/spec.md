# 044 · Retire OpenClaw and configure n8n and Kestra

Beads `self-hosted-1h1.44` · P1 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

An owner moves automation into managed workflows.

## Requirements

- **FR-01.** Remove both OpenClaw declarations, its chart and related installation steps. Provide an explicit migration path for existing instances and user data. Retain Kestra with S3 when needed. Keep model serving outside the main cluster.
- **FR-02.** Use n8n regular mode at home. In queue mode require separate workers, Redis and a shared encryption key reference. Configure concurrency, quotas, webhooks and workflow credentials independently of AI.

## Acceptance criteria and edge cases

A fresh full profile excludes OpenClaw. Queue mode without a worker is blocked. Regular mode alone does not pull in Redis. Workflows cannot inherit cluster operator privileges.

## Dependencies

[020](../020-sso/spec.md), [028](../028-redis/spec.md).
