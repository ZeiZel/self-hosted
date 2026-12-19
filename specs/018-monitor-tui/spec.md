# 018 · Bubble Tea monitoring and navigation

Beads `self-hosted-1h1.18` · P1 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

An on-call engineer opens the intended pod's logs after grouping or refreshing the list.

## Requirements

- **FR-01.** Use one ordered row model for filtering, grouping and navigation. Select by UID and distinguish workloads from pods. Allow one refresh at a time and discard stale detail responses.
- **FR-02.** Provide Overview, Services, Nodes, Updates, Logs, filters, key hints, mock and stale indicators, RBAC errors and missing-metric states. Specify future golden and model tests at 80×24, 120×40 and 160×50.

## Acceptance criteria and edge cases

Enter opens the selected UID after sorting. A vanished pod is never replaced by its neighbor. Long and multilingual names preserve navigation. Log failures leave the TUI open.

## Dependencies

[016](../016-resources/spec.md).
