# Implementation plan 038 · GitLab CE components, storage and authentication

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `kubernetes/releases/gitlab.yaml.gotmpl` · `kubernetes/catalog/gitlab` · `ansible/roles/apps`. Some modules may be new.

**Prerequisites** — [020](../020-sso/spec.md), [028](../028-redis/spec.md), [029](../029-s3/spec.md).

## Implementation sequence

1. Map supported chart values to each component and version.
2. Connect OIDC, S3, Redis and SQL providers.
3. Separate Gitaly storage changes from CI disk changes.

## Compatibility and rollout

Bind the plan to an environment and Git revision. Record the last completed step so a retry cannot repeat irreversible work. Restore the previous lockfile only when the data format remains compatible.
