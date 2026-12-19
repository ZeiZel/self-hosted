# 020 · Authentik sign-in and application integration

Beads `self-hosted-1h1.20` · P0 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

A user reaches authorized services through a common identity provider.

## Requirements

- **FR-01.** Record support for OIDC, SAML, LDAP, trusted headers and forward auth, including native_sso, provisioning, group mapping and edition limits. Identify users by issuer and sub. Require administrator MFA and support session controls and audited emergency access.
- **FR-02.** Prevent direct access around Traefik and strip incoming identity headers. Document Git SSH, SMTP/IMAP, devices, APIs, CI and webhooks separately. Coordinate with middleware work in self-hosted-qd2.3.

## Acceptance criteria and edge cases

Direct bypass of SSO is blocked. Clearly flag secondary sign-in for Plane CE, n8n CE or Stoat. Maximum security blocks incompatible integrations without an approved exception.

## Dependencies

[007](../007-secrets/spec.md), [008](../008-isolation/spec.md).
