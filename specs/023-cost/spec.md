# 023 · OpenCost, VPA and Goldilocks in Headlamp

Beads `self-hosted-1h1.23` · P2 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

An operator compares workload cost with the benefits of a resource change.

## Requirements

- **FR-01.** Extend the existing OpenCost plugin. Offer minimal Prometheus when OpenCost is selected with ELK. Show requests, actuals, P95, recommendations from VPA in Off mode and Goldilocks, and cost per workload, namespace and node.
- **FR-02.** Support on-premises rates, electricity, disk charges, currencies and billing periods. Send proposed changes to the common planner with capacity and field locks intact.

## Acceptance criteria and edge cases

Show resource use and mark cost unavailable when no rate is configured. Headlamp changes survive redeployment. Cost views never expose unauthorized projects.

## Dependencies

[022](../022-headlamp/spec.md), [035](../035-grafana/spec.md).
