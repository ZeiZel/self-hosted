# 002 · The selfhost.yaml format and integration levels

Beads `self-hosted-1h1.2` · P0 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

A package author describes an application once for the catalog and all management interfaces.

## Requirements

- **FR-01.** Define a JSON Schema for selfhost.io/v1alpha1 covering metadata, spec.source, deployment, settings, dependencies, bindings and integrations. Distinguish Basic, Managed and Native by the operations they support.
- **FR-02.** Keep the upstream chart intact. Allow a separate manifest in the catalog and migrate format versions only on explicit request. When kubernetes/catalog/<id>/ has a Chart.yaml but no selfhost.yaml, read only its name and version. Require a matching directory name and assign Basic, local and path `.`.

## Acceptance criteria and edge cases

A chart without metadata shows its Basic limitations. `selfhost apps migrate <id> --to selfhost.io/v1alpha1` prints candidate YAML without executing templates or modifying files. Repeating it on v1alpha1 is idempotent. Reject unsupported versions and paths outside the package. Exclude bulk migration of apps/*.yaml.

## Dependencies

[001](../001-catalog/spec.md).
