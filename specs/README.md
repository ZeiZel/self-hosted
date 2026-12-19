# Selfhost · Spec Kit

Epic `self-hosted-1h1` · [Product and user stories](000-selfhost/spec.md) · [Constitution](../.specify/memory/constitution.md)

[Technical plan](000-selfhost/plan.md) · [Decisions and sources](000-selfhost/research.md) · [Data model](000-selfhost/data-model.md) · [Example selfhost.yaml and API](000-selfhost/contracts/application.md) · [CLI workflows](000-selfhost/quickstart.md) · [Workstreams](000-selfhost/tasks.md)

Each numbered feature corresponds to one Beads issue. Each directory includes requirements in spec.md, the technical plan in plan.md and implementation steps in tasks.md. Follow the dependency graph, with P0 as the highest priority. A specification describes intended behavior. Check Beads for implementation status.

Use `bd show self-hosted-1h1` and `bd ready`. In a fresh clone with sync.remote configured, run `bd bootstrap` first. Dolt holds the current state and .beads/issues.jsonl is an export.

## Catalog, settings and profiles

| Specification | Beads | Priority | Documents | Depends on |
|---|---|---|---|---|
| [001 · Application catalog and strict legacy registry import](001-catalog/spec.md) | `self-hosted-1h1.1` | P0 | [Plan](001-catalog/plan.md) · [Tasks](001-catalog/tasks.md) | — |
| [002 · The selfhost.yaml format and integration levels](002-manifest/spec.md) | `self-hosted-1h1.2` | P0 | [Plan](002-manifest/plan.md) · [Tasks](002-manifest/tasks.md) | 001 |
| [003 · Instances and desired state in Git](003-instances/spec.md) | `self-hosted-1h1.3` | P0 | [Plan](003-instances/plan.md) · [Tasks](003-instances/tasks.md) | 001 |
| [004 · Typed settings and Helm value bindings](004-settings/spec.md) | `self-hosted-1h1.4` | P0 | [Plan](004-settings/plan.md) · [Tasks](004-settings/tasks.md) | 002, 003 |
| [005 · Dependency resolution and on-demand databases](005-resolver/spec.md) | `self-hosted-1h1.5` | P0 | [Plan](005-resolver/plan.md) · [Tasks](005-resolver/tasks.md) | 002, 003 |
| [006 · Installation profiles and license catalog](006-profiles/spec.md) | `self-hosted-1h1.6` | P1 | [Plan](006-profiles/plan.md) · [Tasks](006-profiles/tasks.md) | 004, 005 |

## Security, installation and packages

| Specification | Beads | Priority | Documents | Depends on |
|---|---|---|---|---|
| [007 · Secret management and migration to OpenBao](007-secrets/spec.md) | `self-hosted-1h1.7` | P0 | [Plan](007-secrets/plan.md) · [Tasks](007-secrets/tasks.md) | — |
| [008 · Namespace isolation, RBAC and network policies](008-isolation/spec.md) | `self-hosted-1h1.8` | P0 | [Plan](008-isolation/plan.md) · [Tasks](008-isolation/tasks.md) | — |
| [009 · Security profiles and mandatory delivery controls](009-policies/spec.md) | `self-hosted-1h1.9` | P0 | [Plan](009-policies/plan.md) · [Tasks](009-policies/tasks.md) | 007, 008 |
| [010 · A shared deployment plan for Ansible and Helmfile](010-deploy-plan/spec.md) | `self-hosted-1h1.10` | P0 | [Plan](010-deploy-plan/plan.md) · [Tasks](010-deploy-plan/tasks.md) | 004, 005, 008 |
| [011 · Local, Helm, OCI and Git sources and version locking](011-sources/spec.md) | `self-hosted-1h1.11` | P1 | [Plan](011-sources/plan.md) · [Tasks](011-sources/tasks.md) | 002, 007 |
| [012 · Safe import of third-party charts](012-import/spec.md) | `self-hosted-1h1.12` | P0 | [Plan](012-import/plan.md) · [Tasks](012-import/tasks.md) | 009, 011 |
| [013 · Generate applications from images and publish to Harbor](013-scaffold/spec.md) | `self-hosted-1h1.13` | P1 | [Plan](013-scaffold/plan.md) · [Tasks](013-scaffold/tasks.md) | 004, 012 |
| [014 · Release lifecycle management](014-lifecycle/spec.md) | `self-hosted-1h1.14` | P1 | [Plan](014-lifecycle/plan.md) · [Tasks](014-lifecycle/tasks.md) | 010, 012 |

## Resources and TUI

| Specification | Beads | Priority | Documents | Depends on |
|---|---|---|---|---|
| [015 · Machine inventory and node pools](015-inventory/spec.md) | `self-hosted-1h1.15` | P0 | [Plan](015-inventory/plan.md) · [Tasks](015-inventory/tasks.md) | 003 |
| [016 · Per-service memory and CPU accounting](016-resources/spec.md) | `self-hosted-1h1.16` | P0 | [Plan](016-resources/plan.md) · [Tasks](016-resources/tasks.md) | 005, 015 |
| [017 · Automatic configuration, placement and optimization](017-autoconfig/spec.md) | `self-hosted-1h1.17` | P1 | [Plan](017-autoconfig/plan.md) · [Tasks](017-autoconfig/tasks.md) | 006, 016 |
| [018 · Bubble Tea monitoring and navigation](018-monitor-tui/spec.md) | `self-hosted-1h1.18` | P1 | [Plan](018-monitor-tui/plan.md) · [Tasks](018-monitor-tui/tasks.md) | 016 |
| [019 · Installation wizard and schema-driven TUI forms](019-wizard/spec.md) | `self-hosted-1h1.19` | P1 | [Plan](019-wizard/plan.md) · [Tasks](019-wizard/tasks.md) | 012, 017 |

## Identity, management and access

| Specification | Beads | Priority | Documents | Depends on |
|---|---|---|---|---|
| [020 · Authentik sign-in and application integration](020-sso/spec.md) | `self-hosted-1h1.20` | P0 | [Plan](020-sso/plan.md) · [Tasks](020-sso/tasks.md) | 007, 008 |
| [021 · Shared Selfhost API and operation policies](021-api/spec.md) | `self-hosted-1h1.21` | P1 | [Plan](021-api/plan.md) · [Tasks](021-api/tasks.md) | 010, 020 |
| [022 · Headlamp and the Selfhost plugin](022-headlamp/spec.md) | `self-hosted-1h1.22` | P1 | [Plan](022-headlamp/plan.md) · [Tasks](022-headlamp/tasks.md) | 017, 021 |
| [023 · OpenCost, VPA and Goldilocks in Headlamp](023-cost/spec.md) | `self-hosted-1h1.23` | P2 | [Plan](023-cost/plan.md) · [Tasks](023-cost/tasks.md) | 022, 035 |
| [024 · Active Directory, LDAP and local groups](024-directory/spec.md) | `self-hosted-1h1.24` | P1 | [Plan](024-directory/plan.md) · [Tasks](024-directory/tasks.md) | 020 |
| [025 · Roles, permission matrix and effective access](025-access/spec.md) | `self-hosted-1h1.25` | P1 | [Plan](025-access/plan.md) · [Tasks](025-access/tasks.md) | 021, 024 |
| [026 · AD and access management interfaces](026-access-ui/spec.md) | `self-hosted-1h1.26` | P1 | [Plan](026-access-ui/plan.md) · [Tasks](026-access-ui/tasks.md) | 022, 025 |
| [027 · Temporary access, audit and revocation](027-jit/spec.md) | `self-hosted-1h1.27` | P1 | [Plan](027-jit/plan.md) · [Tasks](027-jit/tasks.md) | 025 |

## Infrastructure and operations

| Specification | Beads | Priority | Documents | Depends on |
|---|---|---|---|---|
| [028 · Migrate Valkey consumers to Redis 8](028-redis/spec.md) | `self-hosted-1h1.28` | P1 | [Plan](028-redis/plan.md) · [Tasks](028-redis/tasks.md) | 005, 007, 010 |
| [029 · Replace MinIO with SeaweedFS or external S3](029-s3/spec.md) | `self-hosted-1h1.29` | P1 | [Plan](029-s3/plan.md) · [Tasks](029-s3/tasks.md) | 005, 007, 010 |
| [030 · Replace Bytebase with CloudBeaver Community](030-cloudbeaver/spec.md) | `self-hosted-1h1.30` | P1 | [Plan](030-cloudbeaver/plan.md) · [Tasks](030-cloudbeaver/tasks.md) | 010, 025 |
| [031 · Replace Consul with CoreDNS and optional Istio Ambient](031-mesh/spec.md) | `self-hosted-1h1.31` | P1 | [Plan](031-mesh/plan.md) · [Tasks](031-mesh/tasks.md) | 007, 008, 010 |
| [032 · Remnawave Node and VLESS routing](032-vpn/spec.md) | `self-hosted-1h1.32` | P1 | [Plan](032-vpn/plan.md) · [Tasks](032-vpn/tasks.md) | 008, 010, 020 |
| [033 · Backups, recovery and an independent copy](033-backup/spec.md) | `self-hosted-1h1.33` | P1 | [Plan](033-backup/plan.md) · [Tasks](033-backup/tasks.md) | 010, 029 |
| [034 · Renovate, maintenance windows and rollback](034-updates/spec.md) | `self-hosted-1h1.34` | P1 | [Plan](034-updates/plan.md) · [Tasks](034-updates/tasks.md) | 011, 014, 033, 039 |
| [035 · Independent Grafana Stack and continuous profiling](035-grafana/spec.md) | `self-hosted-1h1.35` | P1 | [Plan](035-grafana/plan.md) · [Tasks](035-grafana/tasks.md) | 010 |
| [036 · Independent ELK deployment and hybrid logging](036-elastic/spec.md) | `self-hosted-1h1.36` | P1 | [Plan](036-elastic/plan.md) · [Tasks](036-elastic/tasks.md) | 010 |
| [037 · Availability checks, event-driven scaling and device networking](037-operations/spec.md) | `self-hosted-1h1.37` | P2 | [Plan](037-operations/plan.md) · [Tasks](037-operations/tasks.md) | 010, 020 |

## Development and CI

| Specification | Beads | Priority | Documents | Depends on |
|---|---|---|---|---|
| [038 · GitLab CE components, storage and authentication](038-gitlab/spec.md) | `self-hosted-1h1.38` | P1 | [Plan](038-gitlab/plan.md) · [Tasks](038-gitlab/tasks.md) | 020, 028, 029 |
| [039 · GitLab Runner pools and per-job capacity](039-runners/spec.md) | `self-hosted-1h1.39` | P1 | [Plan](039-runners/plan.md) · [Tasks](039-runners/tasks.md) | 017, 038 |
| [040 · Plane CE and automatic GitLab work item links](040-plane/spec.md) | `self-hosted-1h1.40` | P1 | [Plan](040-plane/plan.md) · [Tasks](040-plane/tasks.md) | 038, 039 |
| [041 · Backstage, Coder and Harbor](041-dev-portal/spec.md) | `self-hosted-1h1.41` | P2 | [Plan](041-dev-portal/plan.md) · [Tasks](041-dev-portal/tasks.md) | 020, 038 |
| [042 · SonarQube Community Build, Dependency-Track and DefectDojo](042-dev-security/spec.md) | `self-hosted-1h1.42` | P2 | [Plan](042-dev-security/plan.md) · [Tasks](042-dev-security/tasks.md) | 009, 039 |
| [043 · Flipt and Hoppscotch](043-dev-tools/spec.md) | `self-hosted-1h1.43` | P2 | [Plan](043-dev-tools/plan.md) · [Tasks](043-dev-tools/tasks.md) | 006, 038 |

## Automation and AI

| Specification | Beads | Priority | Documents | Depends on |
|---|---|---|---|---|
| [044 · Retire OpenClaw and configure n8n and Kestra](044-automation/spec.md) | `self-hosted-1h1.44` | P1 | [Plan](044-automation/plan.md) · [Tasks](044-automation/tasks.md) | 020, 028 |
| [045 · LiteLLM and external inference nodes](045-models/spec.md) | `self-hosted-1h1.45` | P1 | [Plan](045-models/plan.md) · [Tasks](045-models/tasks.md) | 025 |
| [046 · Personal MCP sessions through ContextForge](046-mcp/spec.md) | `self-hosted-1h1.46` | P1 | [Plan](046-mcp/plan.md) · [Tasks](046-mcp/tasks.md) | 025, 027 |
| [047 · Connect GitLab, Plane, AFFiNE and n8n to MCP and AI](047-ai-connectors/spec.md) | `self-hosted-1h1.47` | P1 | [Plan](047-ai-connectors/plan.md) · [Tasks](047-ai-connectors/tasks.md) | 040, 044, 045, 046 |

## Home and application catalog

| Specification | Beads | Priority | Documents | Depends on |
|---|---|---|---|---|
| [048 · Communication, AFFiNE and file services](048-collaboration/spec.md) | `self-hosted-1h1.48` | P2 | [Plan](048-collaboration/plan.md) · [Tasks](048-collaboration/tasks.md) | 020, 028, 029 |
| [049 · Home profile and AdGuard Home](049-home/spec.md) | `self-hosted-1h1.49` | P2 | [Plan](049-home/plan.md) · [Tasks](049-home/tasks.md) | 006, 020 |
| [050 · Sure for personal budgeting](050-sure/spec.md) | `self-hosted-1h1.50` | P2 | [Plan](050-sure/plan.md) · [Tasks](050-sure/tasks.md) | 049 |
| [051 · SparkyFitness for noncommercial use](051-fitness/spec.md) | `self-hosted-1h1.51` | P2 | [Plan](051-fitness/plan.md) · [Tasks](051-fitness/tasks.md) | 049 |
| [052 · Migrate the remaining registry to the shared catalog format](052-catalog-migration/spec.md) | `self-hosted-1h1.52` | P2 | [Plan](052-catalog-migration/plan.md) · [Tasks](052-catalog-migration/tasks.md) | 013, 019, 030, 031, 040, 044, 048 |
