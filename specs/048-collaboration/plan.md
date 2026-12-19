# Implementation plan 048 · Communication, AFFiNE and file services

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `kubernetes/catalog` · `kubernetes/charts` · `kubernetes/apps/services.yaml`. Some modules may be new.

**Prerequisites** — [020](../020-sso/spec.md), [028](../028-redis/spec.md), [029](../029-s3/spec.md).

## Implementation sequence

1. Record minimum dependencies and capabilities of existing services.
2. Use distinct grants for mail, mailing lists, chat, documentation and files.
3. Report unsupported sign-in methods in the profile.

## Compatibility and rollout

Enable the feature through the selected profile. Report unsupported capabilities before changing infrastructure. Preserve data when reverting configuration.
