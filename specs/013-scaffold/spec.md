# 013 · Generate applications from images and publish to Harbor

Beads `self-hosted-1h1.13` · P1 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

A team packages a service without writing Go or Ansible.

## Requirements

- **FR-01.** Implement apps init and create with image, port, workload type, probes, network policies, SSO, storage and dependencies. Generate a thin chart-base wrapper, values, schema, selfhost.yaml, README and Helm test.
- **FR-02.** Provide apps test, package and publish with an explicit destination. Run scanning, packaging, signing and Harbor publication from GitLab CI before updating the index. Prevent ID overwrites and credential publication.

## Acceptance criteria and edge cases

A pinned image produces a Native package that works in another checkout without local absolute paths. Missing endpoints never produce invented metrics.

## Dependencies

[004](../004-settings/spec.md), [012](../012-import/spec.md).
