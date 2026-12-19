# Implementation plan 019 · Installation wizard and schema-driven TUI forms

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `cli/internal/tui` · `cli/internal/ui` · `cli/internal/commands`. Some modules may be new.

**Prerequisites** — [012](../012-import/spec.md), [017](../017-autoconfig/spec.md).

## Implementation sequence

1. Keep wizard navigation separate from the unsaved draft.
2. Connect shared widgets to typed fields and live resource estimates.
3. Invalidate obsolete approvals when an earlier choice changes.

## Compatibility and rollout

Parse and validate the candidate before writing. Commit changes atomically. On conflict, leave the current catalog, lockfile and user settings intact.
