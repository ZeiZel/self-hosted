# 015 · Machine inventory and node pools

Beads `self-hosted-1h1.15` · P0 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

An operator sees each node's available resources and assigned roles.

## Requirements

- **FR-01.** Store Ansible facts, CPU architecture, physical RAM, disks, free space, labels, taints and observation time. Collect Allocatable through the observation adapter.
- **FR-02.** Separate control, applications, databases, storage, ci and observability roles. Allow shared roles at home. Represent AI nodes as external endpoints. Remove the fixed four-core and 8 GiB defaults.

## Acceptance criteria and edge cases

Different machines show their own hardware. Flag stale or missing observations. Unreachable servers and external GPU nodes do not increase local capacity.

## Dependencies

[003](../003-instances/spec.md).
