# Decisions and support boundaries

Versions and license terms depend on the selected edition. Record the source, version, license, commercial use rights and SSO support for each package. These decisions supersede earlier proposals. They describe the target state and do not imply that migration has occurred.

## Technology choices

| Area | Decision and constraints |
|---|---|
| Operator tools | Go, Cobra, Bubble Tea and a shared API. Use [Headlamp](https://headlamp.dev/) with the Selfhost plugin, Glance for the user dashboard and Backstage for developers. GPUI is outside this phase. Inventory active Devtron features before retiring it |
| Secrets | [Vault uses BUSL](https://github.com/hashicorp/vault/blob/main/LICENSE). Choose [OpenBao](https://openbao.org/) as the open-source provider and allow existing external Vault integrations |
| Data | Replace Valkey with [Redis 8 under AGPLv3](https://redis.io/legal/licenses/). [GitLab does not support Redis Cluster](https://docs.gitlab.com/install/requirements/). Select a compatible mode per consumer. Install PostgreSQL, MongoDB, MySQL, RabbitMQ, ClickHouse and Supabase only when the dependency graph requires them |
| Storage | Replace MinIO with [SeaweedFS S3](https://github.com/seaweedfs/seaweedfs/wiki/Amazon-S3-API), keep OpenEBS for PVCs and allow external S3. Separate ACLs for artifacts, LFS, uploads, packages, assets and backups |
| Database management | Replace Bytebase with CloudBeaver CE. [Reverse proxy authentication](https://dbeaver.com/docs/cloudbeaver/Reverse-proxy-header-authentication/) conveys users and teams. [Driver support](https://dbeaver.com/docs/cloudbeaver/Server-Architecture/) varies by edition. Enforce SQL roles on the database server |
| Networking | Kubernetes Services and CoreDNS provide discovery. Offer [Istio Ambient](https://istio.io/latest/docs/ambient/architecture/data-plane/) in place of Consul. Keep Calico and Traefik. [Remnawave Node with Xray](https://docs.rw/learn-en/server-routing/) connects to VLESS. Pangolin handles external access while Headscale connects private devices |
| Telemetry | Run ELK and Grafana/Prometheus/Loki independently. [Replace Promtail with Alloy](https://grafana.com/docs/loki/latest/send-data/promtail/), use Pyroscope for profiles and offer Tempo for traces. Loki and Elastic differ in full-text search. Extend [OpenCost in Headlamp](https://headlamp.dev/blog/2024/08/08/opencost-plugin/) with VPA and Goldilocks recommendations |
| Development | GitLab CE and Runner replace TeamCity. Plane CE replaces YouTrack. Retire Hub after migrating users. Select Harbor, Coder, Backstage, Renovate, SonarQube Community Build, Dependency-Track, DefectDojo, Hoppscotch and Flipt independently. Account for the [Flipt v2 FCL](https://github.com/flipt-io/flipt/blob/v2/LICENSE) when filtering for oss-only |
| Communication | Keep Stoat, Stalwart, AFFiNE for documentation, Notesnook, Penpot, Excalidraw, Nextcloud for files and Syncthing. Offer Listmonk only for mailing lists. Exclude additional office and communication suites |
| Automation | Remove OpenClaw. Retain [n8n with its license terms](https://github.com/n8n-io/n8n/blob/master/LICENSE.md) and provision workers for [queue mode](https://docs.n8n.io/hosting/scaling/queue-mode/). Keep Kestra. Host models outside the main cluster |
| Home | AdGuard Home, RSS in Glance, [Sure with Authentik](https://github.com/we-promise/sure/blob/main/docs/hosting/oidc.md) and [SparkyFitness](https://github.com/CodeWithCJ/SparkyFitness/blob/main/LICENSE) subject to commercial use restrictions. Keep Vaultwarden, VERT, MeTube and other existing applications selectable |

Exclude Forgejo, Flagsmith, CloudNativePG, Beszel, a mandatory standalone sing-box client, Actual Budget, extra home media services, ERP, HR, CRM and ITSM. The business profile selects existing organizational tools without introducing corporate record systems.

## Identity and AI

The [Authentik LDAP source](https://docs.goauthentik.io/users-sources/sources/protocols/ldap/) synchronizes users and groups into Authentik. Changing AD group membership requires [delegated permissions](https://learn.microsoft.com/en-us/windows-server/identity/ad-ds/manage/delegation-control-wizard) and a separately managed connector. Local deployments can rely on Authentik groups. Entra ID, FreeIPA and Samba AD remain possible future sources.

| Target | Sign-in and delegation |
|---|---|
| GitLab | [OIDC](https://docs.gitlab.com/administration/auth/oidc/) and personal OAuth grants. [MCP](https://docs.gitlab.com/user/model_context_protocol/mcp_server/) requires a compatible release |
| Plane | [OIDC](https://developers.plane.so/self-hosting/govern/oidc-sso) and [native GitLab integration](https://developers.plane.so/self-hosting/govern/integrations/gitlab) depend on edition. Use webhooks and [MCP with a personal token](https://developers.plane.so/dev-tools/mcp-server) for CE |
| AFFiNE | [OIDC](https://docs.affine.pro/self-host-affine/administer/oauth-2-0) and [workspace BYOK](https://docs.affine.pro/self-host-affine/administer/ai) still require document-level ACL checks |
| n8n | Account for [SSO restrictions](https://n8n.io/pricing/), [tool publication](https://docs.n8n.io/advanced-ai/accessing-n8n-mcp-server/) and the authority of stored workflow credentials |
| Stoat and Stalwart | Check team and device support for the selected release. Document [Stalwart OIDC](https://stalw.art/docs/auth/directories/oidc/) separately from mail protocols |
| Gateways | [LiteLLM](https://docs.litellm.ai/docs/simple_proxy) provides the model API. Evaluate [ContextForge OAuth](https://ibm.github.io/mcp-context-forge/architecture/oauth-design/) for delegation. Require isolation across email changes and grant revocation. Follow [MCP restrictions on token passthrough](https://modelcontextprotocol.io/specification/latest/basic/security_best_practices) |

## Packages and updates

Helm supports [values schemas](https://helm.sh/docs/topics/charts/) and [OCI digest pinning](https://helm.sh/docs/topics/registries/). Reject untrusted [Helmfile templates that execute commands](https://helmfile.readthedocs.io/en/latest/templating/). Account for [uninstallation through installed=false](https://helmfile.readthedocs.io/en/latest/configuration/) and the separate lifecycle of [hook resources](https://helm.sh/docs/topics/charts_hooks/). Inspect packages before publishing and again when the lockfile changes.

[Renovate](https://docs.renovatebot.com/modules/manager/helm-values/) proposes declaration changes in merge requests. [GitLab CI schedules](https://docs.gitlab.com/ci/pipelines/schedules/) trigger the workflow in the configured time zone. Updating the dependency graph does not authorize deployment.
