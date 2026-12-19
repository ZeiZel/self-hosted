# Implementation plan 011 · Local, Helm, OCI and Git sources and version locking

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `cli/internal/catalog` · `kubernetes/.helmfile/repositories.yaml` · `kubernetes/catalog`. Some modules may be new.

**Prerequisites** — [002](../002-manifest/spec.md), [007](../007-secrets/spec.md).

## Implementation sequence

1. Separate transport, local storage and indexing.
2. Write the lockfile only after checking content identity.
3. Show trust key changes before updating.

## Compatibility and rollout

Parse and validate the candidate before writing. Commit changes atomically. On conflict, leave the current catalog, lockfile and user settings intact.
