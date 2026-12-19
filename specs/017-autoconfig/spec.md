# 017 · Automatic configuration, placement and optimization

Beads `self-hosted-1h1.17` · P1 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

A user chooses automatic settings and pins selected fields manually.

## Requirements

- **FR-01.** Support minimal, balanced, performance, high-availability and custom strategies. Account for disks, users, affinity, spread, taints, CPU compatibility, N−1 capacity and headroom. Preserve locked fields.
- **FR-02.** Add plan --add, --remove and --upgrade, settings auto and optimize --dry-run. Support observe, recommend as the default and bounded auto with cooldowns. Include internal tuning and peaks for stateful workloads.

## Acceptance criteria and edge cases

A failed placement identifies the node and limiting constraint. Pinned limits remain unchanged. Without historical measurements automatic tuning never reduces resources.

## Dependencies

[006](../006-profiles/spec.md), [016](../016-resources/spec.md).
