# Data model and invariants

## Entities

| Entity | Identity and ownership | Contents |
|---|---|---|
| Source | Repository ID, catalog administrator | Type, address, credentialsRef, trust key and permitted paths |
| Package | Unique catalog ID and format version | Metadata, spec, integration level and origin. Reject name collisions |
| Lock | Package and version | Chart version, appVersion, Git commit or OCI digest, archive digest, subcharts and images |
| Instance | Cluster, environment, namespace, release | Package and lock references, settings, placement, owner and desired state |
| Capability | Type, scope, provider ID | Supported versions, connection type, consumers and credential references |
| Inventory | Cluster, node, observedAt | Physical capacity, Allocatable, labels, roles, disks and availability |
| Sample | Workload UID, container, interval | Request, limit, usage, source, freshness, OOM events and recommendation |
| Grant | Source, issuer, sub, resource, scope, expiry | Role, group inheritance, justification, approver and revocation result |
| Plan | Immutable ID and digest | Git revision, environment, facts snapshot, dependencies, diff, budget, risks and approvals |
| Operation | Idempotency key and plan digest | Actor, start and finish, last step, status and links to redacted logs |

## Settings and state

- Apply settings in ascending precedence order. Start with chart defaults, then package defaults, profile values, automatic choices for unlocked fields and finally explicit instance settings. The CLI drafts a candidate. Confirmation creates a new revision. Store secrets by reference.
- Replace arrays as a whole unless the field defines a merge key. Distinguish an empty value from an absent field. Ask the operator to resolve two bindings targeting one path.
- Git defines desired state. The read adapter supplies observed state. Display the draft, application result and observation age separately. Lost connectivity means the state is unknown.
- Registering a package creates no instance. Retain the locked version of a running instance even if the catalog drops it. Stop planning if that version cannot be retrieved.
- Resolve dependencies by full ID. Shared providers serve separate databases, users and ACLs. Dedicated providers have independent instances. External providers use references and consume no local capacity.

## Planner

For each resource, sum requests for concurrently running containers, including persistent sidecars. Compare that sum with peak demand during initialization, accounting for restartable init containers already running. Add pod overhead. Place replicas on eligible nodes and count DaemonSets once per eligible node. Never add requests and measured usage as independent costs.

Show remaining Allocatable after requests, measured headroom, reserved capacity and temporary rollout peaks separately. For N−1 planning, repeat placement with each relevant node removed in turn. Identify the constraint preventing placement. Removing a service does not release disk space held by retained volumes.

## Access

Identify users by source and the issuer/sub pair. Detect cycles in nested memberships. Explicit denial takes precedence. Bound permissions by platform role, scope, target service rights and expiration. Record issuance, expiration, revocation and provider confirmation separately. Keep tokens and request bodies out of the audit log.

For example, Backend membership grants read/write access to the Alpha development database. A separate production read grant for incident INC-145 requires two approvers and has a time limit. Its expiry leaves the development role intact.
