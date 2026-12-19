# 032 · Remnawave Node and VLESS routing

Beads `self-hosted-1h1.32` · P1 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

An operator routes selected workloads or all external traffic through an existing VLESS connection.

## Requirements

- **FR-01.** Add a separate Xray-core Node to the Remnawave backend with VLESS outbound credentials from secretRef. Support direct, vpn, selective, internal and blocked profiles with service and domain rules. Start with HTTP or SOCKS for compatible clients.
- **FR-02.** Use a managed egress gateway for transparent routing. Cover DNS, IPv4, IPv6, Pod and Service CIDRs, LAN, control endpoints and the tunnel server. Provide vpn status, test, routes, enable, disable, exit IP and kill switch controls.

## Acceptance criteria and edge cases

A protected workload cannot fall back to direct access when the tunnel fails. DNS and PostgreSQL stay internal. Global routing requires explicit selection and a working recovery path.

## Dependencies

[008](../008-isolation/spec.md), [010](../010-deploy-plan/spec.md), [020](../020-sso/spec.md).
