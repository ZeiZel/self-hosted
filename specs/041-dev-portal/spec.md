# 041 · Backstage, Coder and Harbor

Beads `self-hosted-1h1.41` · P2 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

A team finds service owners and opens authorized development environments.

## Requirements

- **FR-01.** Package Backstage, Coder and Harbor separately. Publish components, ownership, documentation and links to GitLab, CI and Headlamp. Isolate workspaces with a dedicated node pool and quotas.
- **FR-02.** Allow an external registry or GitLab Registry instead of Harbor. Map Authentik groups to projects. Restrict access to other teams' repositories and workspaces.

## Acceptance criteria and edge cases

The catalog works without Coder. Backstage does not require Harbor. A link cannot grant access to another team's project.

## Dependencies

[020](../020-sso/spec.md), [038](../038-gitlab/spec.md).
