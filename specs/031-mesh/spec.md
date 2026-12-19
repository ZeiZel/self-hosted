# 031 · Replace Consul with CoreDNS and optional Istio Ambient

Beads `self-hosted-1h1.31` · P1 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

A home cluster runs without a mesh while an organization enables mTLS in selected namespaces.

## Requirements

- **FR-01.** Move discovery to Kubernetes Services. Remove Consul startup checks, service_registration, connect-inject, DNS references and needs after migration. Keep Calico, Traefik and Gateway API.
- **FR-02.** Provide istiod, ztunnel, optional L7 waypoints, AuthorizationPolicy and Kiali. Check CNI and CRD compatibility before enrolling namespaces. Support incremental rollout and rollback per namespace.

## Acceptance criteria and edge cases

Disabling the mesh removes any dependency on Consul or sidecars. Enabling it preserves intended traffic and denials. Reverting one namespace leaves the rest unchanged.

## Dependencies

[007](../007-secrets/spec.md), [008](../008-isolation/spec.md), [010](../010-deploy-plan/spec.md).
