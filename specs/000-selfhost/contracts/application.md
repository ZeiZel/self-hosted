# Package and settings contract

Target format for features 001–014. This example describes an application with an optional cache. The example.invalid addresses are placeholders. Keep the descriptor outside the downloaded archive.

```yaml
apiVersion: selfhost.io/v1alpha1
kind: Application
metadata:
  name: weather-api
  displayName: Weather API
  category: development
  version: 1.2.0
  license: Apache-2.0
spec:
  source:
    type: oci
    url: oci://harbor.example.invalid/team/weather-api
    version: 2.4.0
  deployment:
    namespace: development
    replicas: 1
  settings:
    schema: selfhost/settings.schema.json
  dependencies:
    - capability: postgresql
      mode: shared
      required: true
    - capability: redis
      required: false
      enabledWhen: cache.enabled
  bindings:
    replicas:
      target: /server/replicas
    memoryLimit:
      target: /server/resources/limits/memory
  authentication:
    provider: authentik
    method: oidc
  network:
    ingress: true
    vpn: direct
    mesh: optional
  monitoring:
    enabled: true
    metricsPath: /metrics
    metricsPort: 9090
  backup:
    enabled: true
    retention: 30d
  updates:
    patch: automatic
    minor: approval
    major: manual
```

## Integration levels

| Level | Supported behavior |
|---|---|
| Basic | Original Helm chart, rendering, resource estimates, values editing, installation, version management and policy-controlled removal |
| Managed | JSON Pointer bindings, settings schema, dependencies and declared integrations |
| Native | Standard chart-base wrapper, built-in settings and supported Selfhost policies |

Packages can contain Chart.yaml, Chart.lock, values.yaml, values.schema.json, templates, selfhost.yaml and a selfhost/ directory with settings.schema.json, profiles.yaml, integrations.yaml and an icon. For an ordinary archive, create the descriptor alongside it in the catalog. Keep schemas and resources within the package root. Reject untrusted external schema references and never run package scripts.

## Parameter bindings

```json
{
  "type": "object",
  "properties": {
    "replicas": {"type": "integer", "minimum": 1, "maximum": 20, "default": 1},
    "memoryLimit": {"type": "string", "x-selfhost": {"widget": "memory"}},
    "cache": {"type": "object", "properties": {"enabled": {"type": "boolean", "default": false}}}
  }
}
```

The replicas binding changes only /server/replicas. The cache.enabled condition reads a Boolean field without running a shell expression. Database bindings specify host, port, database and user paths, the agent injection method and how to disable the bundled database. Report unsupported fields as errors rather than silently accepting empty changes.

## API exchange

| Method and v1 resource | Request | Result |
|---|---|---|
| GET /packages and /instances | source, environment, namespace | Authorized catalog and instances with provenance |
| GET /instances/{id}/settings | revision | Schema, editable fields and masked values |
| POST /plans | target, action, changes, baseRevision | Plan ID, digest, diff, allocations, approvals and blockers |
| POST /operations | plan ID, digest, Idempotency-Key | New or existing operation ID |
| GET /operations/{id} | identifier | Progress, redacted diagnostics and resume eligibility |
| GET /access/effective | subject, resource | Source and expiry of each permission |
| POST /access/requests | scope, resource, reason, ttl | Approval request status |

Derive the actor from the verified session. The instance ID must encode the complete key unambiguously. Return code, message, field, source and correlation ID for errors. Use 403 for denied access, 409 for conflicting revisions or locks and 422 for an infeasible plan. Never include secret values in error responses.
