# 016 · Per-service memory and CPU accounting

Beads `self-hosted-1h1.16` · P0 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

An operator compares projected capacity with actual usage before and after deployment.

## Requirements

- **FR-01.** Aggregate requests and limits across all containers, replicas, sidecars, effective init peaks, pod overhead and eligible DaemonSet nodes. Count shared dependencies once. Remove synthetic 128 Mi and 512 Mi defaults and the one-replica assumption.
- **FR-02.** Provide resources filters for service, namespace and node plus JSON output. Separate desired and observed values, requests, limits, actual usage, P95 and recommendations. Include source, time window, OOM events, rollout peaks and reserves without double counting.

## Acceptance criteria and edge cases

Two replicas with 256 Mi and 64 Mi containers request 640 Mi before overhead. Missing limits or Prometheus data never appear as zero. Identify the specific node with insufficient capacity.

## Dependencies

[005](../005-resolver/spec.md), [015](../015-inventory/spec.md).
