# Implementation plan 041 · Backstage, Coder and Harbor

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `kubernetes/catalog` · `kubernetes/releases` · `kubernetes/apps`. Some modules may be new.

**Prerequisites** — [020](../020-sso/spec.md), [038](../038-gitlab/spec.md).

## Implementation sequence

1. Define each package's settings and catalog owner.
2. Bind templates and links to GitLab and workspace permissions.
3. Separate public service descriptions from protected data.

## Compatibility and rollout

Enable the feature through the selected profile. Report unsupported capabilities before changing infrastructure. Preserve data when reverting configuration.
