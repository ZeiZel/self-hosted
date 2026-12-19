# 030 · Replace Bytebase with CloudBeaver Community

Beads `self-hosted-1h1.30` · P1 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

A developer uses authorized database connections in the browser.

## Requirements

- **FR-01.** Integrate CloudBeaver CE with Authentik reverse proxy authentication, user-header and team-header. Disable direct and anonymous access. Issue personal SQL roles separately through the database policy.
- **FR-02.** List compatible CE drivers without introducing platform quotas. Migrate connection definitions without passwords. Keep SQL review in GitLab CI separate from database access. Retire Bytebase after migration.

## Acceptance criteria and edge cases

Ignore forged group headers. QA can see test databases. Production requires an explicit grant. Identify unsupported drivers in the catalog.

## Dependencies

[010](../010-deploy-plan/spec.md), [025](../025-access/spec.md).
