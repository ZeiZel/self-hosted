# Implementation plan 039 · GitLab Runner pools and per-job capacity

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `kubernetes/catalog/gitlab` · `kubernetes/releases/gitlab.yaml.gotmpl` · `ansible/roles/apps/tasks/infrastructure/gitlab.yml` · `cli/internal/planner`. Some modules may be new.

**Prerequisites** — [017](../017-autoconfig/spec.md), [038](../038-gitlab/spec.md).

## Implementation sequence

1. Map manager, runner and job concurrency settings.
2. Calculate pod resources including helpers, services and temporary disk.
3. Apply separate quotas and protected deployment tags.

## Compatibility and rollout

Enable the feature through the selected profile. Report unsupported capabilities before changing infrastructure. Preserve data when reverting configuration.
