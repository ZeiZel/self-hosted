# 001 · Application catalog and strict legacy registry import

Beads `self-hosted-1h1.1` · P0 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User stories

**US1 · P0.** An operator runs `selfhost services list` in an existing checkout and sees a stable list of services, their sources and their desired enablement. The display distinguishes configuration from actual installation in a cluster.

**US2 · P0.** An author adds a package at `kubernetes/catalog/<id>/selfhost.yaml`. The command `selfhost apps list --json` shows it even when it has no instances. The package stays out of capacity calculations and deployments until selected.

## Functional requirements

- **FR-01.** Introduce Go models for Package and Instance. A package has an ID, source and version. Identify each instance by cluster, environment, namespace and release. A package can have multiple instances.
- **FR-02.** Read `kubernetes/apps/*.yaml` deterministically. Keep repo, chart, version, namespace, installed, needs, valueFiles, source location and whether installed was explicit. Default a missing installed field to true only for legacy entries. Reading files must leave them unchanged.
- **FR-03.** Merge identical legacy declarations into a single entry and warn with both paths. This supports the duplicate openclaw entries in ai.yaml and _others.yaml until retirement. If any field differs, including an unknown one, return an error naming the service and both files. Reject duplicate keys within a YAML file. Keep potential secrets out of diagnostics.
- **FR-04.** Read the minimum manifest header with `apiVersion: selfhost.io/v1alpha1`, `kind: Application`, `metadata.name`, `metadata.version`, `spec.source.type` and a source reference. Reject unknown versions, legacy ID collisions and directory names that differ from package names. Allow an absent catalog directory. [Feature 002](../002-manifest/spec.md) covers the full schema.
- **FR-05.** Preserve existing commands and the public JSON contract of services list. Support table and JSON output with provenance in apps list. Send diagnostics to stderr. Share one adapter between services and balance. Do not add direct Helm or Kubernetes calls.

## Acceptance criteria

- **SC-01.** Identical openclaw declarations yield one entry and a warning. A namespace mismatch fails without producing a partial plan.
- **SC-02.** A new package with no instances appears only in the package list. Balance, SQLite and Helmfile remain unchanged. File traversal order has no effect on output.
- **SC-03.** YAML errors include a source path and line number when available. An empty catalog directory preserves legacy behavior.

## Scope

Read and display local metadata. Separate features cover remote sources, instance writes, plan execution and OpenClaw retirement.
