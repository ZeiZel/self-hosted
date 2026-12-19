# Implementation plan 049 · Home profile and AdGuard Home

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `kubernetes/catalog` · `ansible/roles` · `kubernetes/envs`. Some modules may be new.

**Prerequisites** — [006](../006-profiles/spec.md), [020](../020-sso/spec.md).

## Implementation sequence

1. Separate LAN DNS from Kubernetes service discovery.
2. Provide a distinct administration route and fallback DNS.
3. Show home dependencies with enterprise options disabled.

## Compatibility and rollout

Enable the feature through the selected profile. Report unsupported capabilities before changing infrastructure. Preserve data when reverting configuration.
