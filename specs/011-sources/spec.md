# 011 · Local, Helm, OCI and Git sources and version locking

Beads `self-hosted-1h1.11` · P1 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

A developer connects a third-party or corporate catalog.

## Requirements

- **FR-01.** Implement repos add, list, update and validate for official, organization, local, community and external sources with credentialsRef. Lock package and chart versions separately from appVersion. Record OCI digests, Git commits and dependencies.
- **FR-02.** Limit paths, archive size and extraction. Reject links outside the root and floating references at execution time. Fetch through isolated Ansible automation and retain a verified cache. Require approval if content changes under an existing version.

## Acceptance criteria and edge cases

A local chart, archive, Harbor artifact or Git subdirectory can be resolved reproducibly. An unavailable source leaves the previous index intact. A digest mismatch blocks application.

## Dependencies

[002](../002-manifest/spec.md), [007](../007-secrets/spec.md).
