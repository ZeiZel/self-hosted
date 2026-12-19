# Technical plan

[Constitution](../../.specify/memory/constitution.md) · [Specification](spec.md) · [Workstreams](tasks.md)

## Integration points

| Starting point | Planned change |
|---|---|
| cli/internal/commands/services.go combines apps/*.yaml. SQLite holds selections | Introduce a shared Go catalog with instances and settings in Git. Keep SQLite as a cache |
| cli/internal/commands/balance.go assumes four cores and 8 GiB. cluster/client.go reads the first container | Use Ansible facts, Allocatable, manifests rendered with all containers and time series for actual usage |
| cli/internal/tui displays and selects rows in different orders | Share one row model keyed by UID, cancel stale requests and support operation without metrics |
| kubernetes/.helmfile/releases.yaml.gotmpl defaults a missing installed field to true | Generate an explicit approved release list. Preserve the old default when reading legacy entries |
| ansible/roles/infrastructure/tasks/apps.yml and databases.yml contain per-service tasks | Execute the dependency graph through all.yml while retaining tags. Reserve local deploy-releases.yml for development |
| kubernetes/chart-base renders common resources | Apply the constitution, support bindings and check the rendered output of third-party charts |

## Change flow

```mermaid
flowchart LR
  CLI[Go CLI and TUI] --> Core[Catalog and planner]
  UI[Headlamp] --> API[Selfhost API]
  API --> Core
  Git[Git and lockfile] --> Core
  Facts[Facts and observations] --> Core
  Core --> Diff[Permissions, budget and diff]
  Diff --> Review[Approved revision]
  Review --> Ansible[Ansible all.yml]
  Ansible --> Helmfile
  Helmfile --> K8s[Kubernetes]
  K8s --> Facts
```

## Migrating an existing environment

1. Preserve original names, release history and volume references. Report differences among Git, SQLite and observed state. Discovery is read-only.
2. Protect secrets and network access. Separate identity infrastructure from applications. Keep controlled emergency access until the new sign-in path is available.
3. Compare plans against legacy releases before enabling changes. Process only the approved set and record the last successful step for resume.
4. Migrate one stateful component at a time with an independent backup. Document when writes stop, when to revert and which schema changes prevent rollback. Switch a single consumer first.
5. Move interfaces and connectors to shared contracts. Retire old releases in a separately approved change after all consumers have switched.

## Constraints

Keep legacy plaintext secrets out of package rendering. Never turn user parameters into arbitrary shell commands. Bind a plan to one environment. Disclose API version changes, unsupported setting types and missing safe rollback paths before approval.

Memory figures discussed during planning are illustrative. Display values derived from the current plan and observations. Specification acceptance criteria describe future checks and make no claim that tests have run.
