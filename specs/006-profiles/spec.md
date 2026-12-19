# 006 · Installation profiles and license catalog

Beads `self-hosted-1h1.6` · P1 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

A user selects a home or organization profile and configures availability independently.

## Requirements

- **FR-01.** Support minimal, home, homelab, developer, team, business, enterprise, full and custom. Keep availability, resources and security independent. Resolve alternatives and conflicts explicitly in full.
- **FR-02.** Provide profile list, plan and export, catalog search, info and dependencies, and an oss-only filter. Record editions, SPDX identifiers, restrictions and required dependencies. Index updates never install packages.

## Acceptance criteria and edge cases

Home can use a single node. A lab can run enterprise without HA. Full excludes incompatible or unlicensed combinations. Unknown licenses require an owner decision.

## Dependencies

[004](../004-settings/spec.md), [005](../005-resolver/spec.md).
