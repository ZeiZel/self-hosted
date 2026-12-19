# 037 · Availability checks, event-driven scaling and device networking

Beads `self-hosted-1h1.37` · P2 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

An owner selects only the operational tools required for the installation.

## Requirements

- **FR-01.** Provide independent Uptime Kuma, Gatus, KEDA and Headscale packages. Distinguish external availability checks, declarative probes, queue triggers and private device access.
- **FR-02.** Prevent two controllers from managing the same scale target. Allow external probes and preserve the last known state during cluster outages. Separate Headscale device connectivity from VLESS egress.

## Acceptance criteria and edge cases

Gatus can run without Kuma. KEDA respects the safe minimum when a metric is unavailable. Headscale leaves external traffic routing unchanged.

## Dependencies

[010](../010-deploy-plan/spec.md), [020](../020-sso/spec.md).
