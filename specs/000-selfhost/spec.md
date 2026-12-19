# 000 · Modular Selfhost platform

**Epic** `self-hosted-1h1` · Decisions as of December 19, 2026 · [All 52 specifications](../README.md) · [Plan](plan.md)

## Product

Home server owners and organization administrators choose applications from one catalog. A profile supplies starting defaults. Operators can independently adjust the application set, availability, security and resource allocation. Before deployment, the platform explains each dependency, permission and capacity requirement.

## Priority user stories

### US1 · P0 · Bring your own chart

A developer imports a local Helm chart. The platform displays provenance, versions, risks, possible bindings and the resource budget. Selecting a development instance adds only that instance and missing dependencies to the plan. Reimporting the same version leaves running applications alone. A digest mismatch blocks the operation.

### US2 · P0 · Home server

An owner selects Nextcloud for files, Glance for RSS, Sure for budgeting and optionally AdGuard Home. The platform offers local Authentik groups and estimates available memory. AD, Istio, Elastic, AI, CI and corporate services remain optional. Enabling fitness or financial applications gives no permission to send data to external models.

### US3 · P0 · Organization

An administrator connects AD and grants the Backend group access to project Alpha. After signing in through Authentik, a developer sees authorized projects, documents and tools. The developer creates a branch for DEV-142. A dedicated runner pool runs the pipeline and Plane reflects the merge request status. Unrelated projects stay inaccessible. Revoking membership changes effective access and creates an audit record.

### US4 · P1 · Operations

An operator opens a workload in Headlamp or the TUI and compares requests, limits, actual usage, P95 and recommendations. The preview shows the capacity impact on each node and the risk of failure. Approval saves a new revision. The interface flags missing metrics. With ELK alone, operators can select Prometheus separately for resource accounting.

### US5 · P1 · Personal AI access

A user connects an IDE to a single MCP endpoint, grants service access and acts with personal permissions. Documents the user cannot read never enter the model context. Losing a provider cannot open another route to someone else's data.

## Platform acceptance criteria

- **SC-01.** Users can add an application without changing Go, Ansible or interface code. Two instances of a package have independent versions, access policies and data.
- **SC-02.** The same Git revision, lockfile, machine facts and settings produce the same plan in CLI, TUI and Headlamp. Reapplying it creates no duplicates.
- **SC-03.** Every changed resource has an associated instance, actor and reason. Importing or previewing an unapproved operation leaves the cluster unchanged.
- **SC-04.** Support no centralized logging, Grafana Stack, Elastic Stack and hybrid operation. Disabling a module preserves its data.
- **SC-05.** Show migration progress per consumer. Missing dependencies, insufficient storage and edition restrictions each produce an actionable explanation before execution.

## Boundaries

AD, Kubernetes and application authorization retain their respective responsibilities. Profiles can operate without GPUs, Windows domains, full monitoring or the entire catalog. Compatibility, licenses and available capacity constrain the full profile. Reverse proxy authentication alone does not establish native SSO.

[Service decisions](research.md) · [Data model](data-model.md) · [Contracts](contracts/application.md) · [CLI scenarios](quickstart.md) · [Workstreams](tasks.md)
