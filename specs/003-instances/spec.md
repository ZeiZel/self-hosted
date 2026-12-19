# 003 · Instances and desired state in Git

Beads `self-hosted-1h1.3` · P0 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

An operator manages development, staging and production instances of the same application independently.

## Requirements

- **FR-01.** Store cluster, environment, namespace, release, packageRef, version, enabled state, settings and a lockfile reference in Git. Explicit instance settings override profile and package defaults.
- **FR-02.** Make services list, select, enable, summary and planning use the same state. Preview differences between SQLite preferences and env.yaml before migration. Resolve conflicts explicitly and keep SQLite for the cache and operation progress.

## Acceptance criteria and edge cases

Changing dev leaves production untouched. The same inputs yield the same plan after a restart or fresh checkout. Warn before discarding unsaved preferences.

## Dependencies

[001](../001-catalog/spec.md).
