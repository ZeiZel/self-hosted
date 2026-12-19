# 005 · Dependency resolution and on-demand databases

Beads `self-hosted-1h1.5` · P0 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

An operator installs only the dependencies of selected applications.

## Requirements

- **FR-01.** Distinguish Chart.yaml dependencies, release needs and capabilities such as postgresql, redis, s3, smtp, oidc, secrets, metrics, tracing, vpn, mcp and openai-compatible. Evaluate optional dependencies and enabledWhen without executing code.
- **FR-02.** Build a deterministic DAG. Validate namespaces, versions and auto, shared, dedicated or external modes. Disable bundled databases explicitly. Report full cycle and conflict paths. Provision separate databases, roles and grants.

## Acceptance criteria and edge cases

Selecting Nextcloud alone does not pull in MongoDB, RabbitMQ or ClickHouse. External databases consume no local RAM budget. Removing the last consumer marks the database unused and preserves it.

## Dependencies

[002](../002-manifest/spec.md), [003](../003-instances/spec.md).
