# 033 · Backups, recovery and an independent copy

Beads `self-hosted-1h1.33` · P1 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

An operator restores an application and its data to a selected recovery point.

## Requirements

- **FR-01.** Define responsibilities for Velero, Restic, native database backups and Zerobyte. Support schedules, retention, encryption, external destinations, RPO, RTO and backup usability reports.
- **FR-02.** Associate data with manifests, versions, secret references and permission recovery. Restore to an isolated namespace and require manual cutover. Keep an independent copy outside the source cluster.

## Acceptance criteria and edge cases

An unavailable backup destination blocks upgrades requiring a backup. Restoration cannot overwrite production. Reports distinguish existing archives from verified restores.

## Dependencies

[010](../010-deploy-plan/spec.md), [029](../029-s3/spec.md).
