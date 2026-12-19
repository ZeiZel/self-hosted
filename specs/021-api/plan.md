# Implementation plan 021 · Shared Selfhost API and operation policies

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `cli/internal/api` · `cli/internal/commands` · `cli/internal/cluster` · `cli/internal/telegram`. Some modules may be new.

**Prerequisites** — [010](../010-deploy-plan/spec.md), [020](../020-sso/spec.md).

## Implementation sequence

1. Define API types, domain errors and required scopes.
2. Separate reads from queued, approved execution.
3. Return the original ID for retries and reject changed payloads under the same key.

## Compatibility and rollout

Bind the plan to an environment and Git revision. Record the last completed step so a retry cannot repeat irreversible work. Restore the previous lockfile only when the data format remains compatible.
