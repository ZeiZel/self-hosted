# 010 · A shared deployment plan for Ansible and Helmfile

Beads `self-hosted-1h1.10` · P0 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

An operator deploys selected instances without adding a separate Ansible task per service.

## Requirements

- **FR-01.** Pass a typed plan to the infrastructure role with the environment, ordered releases, valueFiles, needs, lockfile and checksum. Generate Helmfile input from an allowlist and detect name collisions with unrelated releases.
- **FR-02.** Replace hardcoded lists in apps.yml and databases.yml with reusable steps. Preserve all.yml tags, --check, diff, resume, local deploy release and redaction. Reject stale plans when Git revision or execution context changes.

## Acceptance criteria and edge cases

Repeating a plan with no changes produces an empty diff. A failed dependency blocks its consumers. Importing or disabling a package never implicitly uninstalls a release via installed=false.

## Dependencies

[004](../004-settings/spec.md), [005](../005-resolver/spec.md), [008](../008-isolation/spec.md).
