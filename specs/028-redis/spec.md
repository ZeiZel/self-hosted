# 028 · Migrate Valkey consumers to Redis 8

Beads `self-hosted-1h1.28` · P1 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

An operator selects a compatible cache or queue when connecting a service.

## Requirements

- **FR-01.** Use the AGPLv3 option for Redis 8. Check compatibility with pinned clients before switching. Support standalone, Sentinel, cluster and external modes. Reject Redis Cluster for GitLab. Isolate durable queues from evictable caches.
- **FR-02.** Replace valkey-primary and valkey-master DNS references, initialization, ACLs, TLS, metrics, policies and registry entries. Pause writes, back up persistent state and document recovery before moving data.

## Acceptance criteria and edge cases

A GitLab cluster-mode configuration fails before deployment. Profiles without Redis consumers install no Redis instance. Rollback keeps queues separate.

## Dependencies

[005](../005-resolver/spec.md), [007](../007-secrets/spec.md), [010](../010-deploy-plan/spec.md).
