# Selfhost constitution

Version 1.0.0 · December 19, 2026 · Target architecture

Use English for project communication, documentation, specifications, issue records, code comments and user-facing messages.

1. **One application model.** Built-in applications and user charts follow the same lifecycle. Packages describe capabilities. Instances specify placement and settings. Import never installs software.
2. **One source of desired state.** Git stores configuration, secret references and versions. SQLite stores cache entries and operation progress. Record the source and time of every observation. Missing measurements do not imply zero consumption.
3. **Separation of responsibilities.** CLI, TUI and Headlamp request the same plan. Kubernetes changes follow Ansible all.yml → infrastructure → Helmfile. Dedicated connectors handle delegated AD writes and token issuance. Interfaces never receive cluster-admin.
4. **Isolation.** Authenticate through Authentik, enforce authorization at the target service and grant the least privilege required. Keep user tokens personal and secrets out of Git, logs and plans. Document edition limits for each integration.
5. **Security baseline.** Use unprivileged containers, read-only root filesystems, dedicated service accounts, RBAC, targeted NetworkPolicies, requests and limits, pinned images, probes and monitoring. Exceptions require an owner, rationale, scope and expiration. Isolate imports from secrets, live kubeconfig files and execution of package code on the controller.
6. **Data protection.** Stopping a workload, uninstalling a release and destroying data are separate actions. Removing the last consumer preserves its database. Stateful migrations require backups, a recovery procedure and explicit cutover.
7. **Change management.** Give each feature a specs/NNN-name directory with requirements, a plan and implementation steps. Track ownership, status and blockers in Beads. Acceptance criteria describe the expected result. Unverified code does not establish production readiness.
8. **Decision precedence.** Later owner decisions supersede earlier alternatives. Version contract changes, document compatibility and update .docs/architecture.md. Never weaken security to preserve compatibility.
