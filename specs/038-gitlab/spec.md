# 038 · GitLab CE components, storage and authentication

Beads `self-hosted-1h1.38` · P1 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

A team configures GitLab independently of its CI runner pools.

## Requirements

- **FR-01.** Expose Webservice replicas and Puma workers, Sidekiq queues and concurrency, GitLab Shell, Gitaly CPU, RAM and PVC, PostgreSQL, Redis HA and S3 for LFS, uploads, artifacts, packages and backups. Choose the built-in registry or Harbor.
- **FR-02.** Configure Authentik OIDC, Gateway API routes, groups, protected branches, timeouts and retention. Start from chart 8.8.2, honor mandatory upgrade steps and account for data compatibility. Coordinate gitlab-ingress retirement with self-hosted-qd2.4.

## Acceptance criteria and edge cases

Changing Sidekiq leaves CI settings intact. Preview memory for all components and separate Gitaly storage. Block cutover if version compatibility is unknown.

## Dependencies

[020](../020-sso/spec.md), [028](../028-redis/spec.md), [029](../029-s3/spec.md).
