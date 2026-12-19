# Implementation plan 020 · Authentik sign-in and application integration

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `kubernetes/releases` · `kubernetes/chart-base` · `kubernetes/catalog`. Some modules may be new.

**Prerequisites** — [007](../007-secrets/spec.md), [008](../008-isolation/spec.md).

## Implementation sequence

1. Map authentication methods to browser and machine routes.
2. Trust identity headers only from the verified proxy and prevent direct access.
3. Show the extent of SSO support and available revocation methods.

## Compatibility and rollout

Roll out one access boundary at a time. Keep an audited emergency access path. If an identity provider fails, deny new grants and restore the last approved policy without reactivating revoked credentials.
