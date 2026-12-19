# Implementation plan 032 · Remnawave Node and VLESS routing

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `kubernetes/charts/remnawave` · `ansible/roles` · `cli/internal/commands` · `plugins/headlamp`. Some modules may be new.

**Prerequisites** — [008](../008-isolation/spec.md), [010](../010-deploy-plan/spec.md), [020](../020-sso/spec.md).

## Implementation sequence

1. Separate profile management from Xray traffic handling.
2. Add domain, DNS and internal routing exclusions.
3. Show failure behavior and the most recent exit IP observation.

## Compatibility and rollout

Bind the plan to an environment and Git revision. Record the last completed step so a retry cannot repeat irreversible work. Restore the previous lockfile only when the data format remains compatible.
