# Implementation plan 024 · Active Directory, LDAP and local groups

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `cli/internal/access` · `kubernetes/releases/authentik.yaml.gotmpl` · `ansible/roles`. Some modules may be new.

**Prerequisites** — [020](../020-sso/spec.md).

## Implementation sequence

1. Add connection settings and an allowed OU selector.
2. Track record ownership, direct membership and inherited membership separately.
3. Read back and audit every AD write.

## Compatibility and rollout

Roll out one access boundary at a time. Keep an audited emergency access path. If an identity provider fails, deny new grants and restore the last approved policy without reactivating revoked credentials.
