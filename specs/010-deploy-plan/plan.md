# Implementation plan 010 · A shared deployment plan for Ansible and Helmfile

[Requirements](spec.md) · [Constitution](../../.specify/memory/constitution.md) · [Shared data model](../000-selfhost/data-model.md)

**Affected paths** — `cli/internal/ansible` · `ansible/all.yml` · `ansible/roles/infrastructure` · `kubernetes/.helmfile`. Some modules may be new.

**Prerequisites** — [004](../004-settings/spec.md), [005](../005-resolver/spec.md), [008](../008-isolation/spec.md).

## Implementation sequence

1. Define the plan document and the result of each step.
2. Pass validated structured arguments through the Ansible role.
3. Bind resume to the plan digest and the set of completed nodes.

## Compatibility and rollout

Bind the plan to an environment and Git revision. Record the last completed step so a retry cannot repeat irreversible work. Restore the previous lockfile only when the data format remains compatible.
