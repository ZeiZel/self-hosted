# 039 · GitLab Runner pools and per-job capacity

Beads `self-hosted-1h1.39` · P1 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

A team lead configures build concurrency and the resources of individual CI jobs separately.

## Requirements

- **FR-01.** Reconcile install=false with runner registration. Support a managed release or external Runner. Provide small, standard, heavy, security, deploy and optional gpu pools. Account for manager replicas, concurrent, limit, tags, protected status and node pools.
- **FR-02.** Configure CPU, memory and ephemeral-storage requests and limits separately for build, helper and service containers. Separate PVCs from S3 cache. Disable privileged mode by default. Compute peak concurrent pods across managers and quotas.

## Acceptance criteria and edge cases

Four jobs requesting 4 Gi of RAM and 20 Gi of disk each require 16 Gi and 80 Gi respectively, plus helpers and services. Retrying registration creates no duplicate. Untrusted branches cannot use deploy runners.

## Dependencies

[017](../017-autoconfig/spec.md), [038](../038-gitlab/spec.md).
