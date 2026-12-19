# 043 · Flipt and Hoppscotch

Beads `self-hosted-1h1.43` · P2 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

A developer manages feature flags and tests APIs inside the platform.

## Requirements

- **FR-01.** Use Flipt for flags and Hoppscotch for collections. Separate development, staging and production, versions and backups. Record the Flipt v2 FCL and SSO support by edition.
- **FR-02.** Grant SDKs only the read permissions they need. Limit production changes to the assigned group. Keep collection credentials private and prevent the shared proxy from exposing internal APIs.

## Acceptance criteria and edge cases

The oss-only filter excludes incompatible Flipt editions with an explanation. A staging flag cannot affect production. Do not install Forgejo or Flagsmith.

## Dependencies

[006](../006-profiles/spec.md), [038](../038-gitlab/spec.md).
