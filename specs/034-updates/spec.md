# 034 · Renovate, maintenance windows and rollback

Beads `self-hosted-1h1.34` · P1 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

An operator tracks chart and image updates and selects a deployment schedule.

## Requirements

- **FR-01.** Configure Renovate managers for Helm values, apps YAML and gotmpl. Support cron, time zone, minimum age, exclusions, per-service rules, security-only filtering and updates check/apply/schedule/history/rollback.
- **FR-02.** A scheduled GitLab pipeline opens an MR. CI checks policies, the plan and signatures. Automate only approved stateless patches. Require approval and backup for GitLab, identity services, databases and major releases. Notify via Telegram.

## Acceptance criteria and edge cases

Image updates appear even when the chart version is unchanged. Deployment stays within its maintenance window. Failed health checks never trigger a blind rollback across incompatible schemas.

## Dependencies

[011](../011-sources/spec.md), [014](../014-lifecycle/spec.md), [033](../033-backup/spec.md), [039](../039-runners/spec.md).
