# Implementation plan 018 · Bubble Tea monitoring and navigation

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `cli/internal/tui/monitor.go` · `cli/internal/tui/poddetail.go` · `cli/internal/cluster`. Some modules may be new.

**Prerequisites** — [016](../016-resources/spec.md).

## Implementation sequence

1. Unify the displayed and selectable rows around stable UIDs.
2. Associate log and event responses with the active selection generation.
3. Preserve focus on resize and show when the selected pod disappears.

## Compatibility and rollout

Enable the feature through the selected profile. Report unsupported capabilities before changing infrastructure. Preserve data when reverting configuration.
