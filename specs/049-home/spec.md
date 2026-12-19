# 049 · Home profile and AdGuard Home

Beads `self-hosted-1h1.49` · P2 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

An owner keeps home DNS available during Kubernetes maintenance.

## Requirements

- **FR-01.** Offer AdGuard Home for DNS with internal administration through Authentik. Support deployment on a dedicated node using Ansible and a fallback DNS service. Retain CoreDNS for svc.cluster.local.
- **FR-02.** Retain Glance with RSS, Nextcloud, Vaultwarden, Syncthing, VERT and MeTube. Avoid redundant media, PDF and RSS servers. Configure local Family, Parents, Children and Guests groups with isolated storage.

## Acceptance criteria and edge cases

Home works without AD or a mesh. Dedicated DNS continues serving the LAN during a cluster UI outage. Prohibit open recursive DNS on the public network.

## Dependencies

[006](../006-profiles/spec.md), [020](../020-sso/spec.md).
