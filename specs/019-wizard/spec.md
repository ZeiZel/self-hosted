# 019 · Installation wizard and schema-driven TUI forms

Beads `self-hosted-1h1.19` · P1 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

A user configures the platform before approving the deployment plan.

## Requirements

- **FR-01.** Guide the user through inventory, profile, catalog, dependencies, networking and VPN, telemetry, security with backup and updates, then the final diff. Show each choice's resource impact.
- **FR-02.** Generate lists and forms from schemas. Support search, arrays, secretRef, cancellation, back navigation, reset, locks and manual versus automatic comparisons. Never print secrets or apply changes on exit.

## Acceptance criteria and edge cases

Cancel preserves the previous revision. The same inputs produce the same plan in CLI and TUI. Explain unavailable integrations and mark invalid fields.

## Dependencies

[012](../012-import/spec.md), [017](../017-autoconfig/spec.md).
