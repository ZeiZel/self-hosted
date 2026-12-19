# Client access contracts

The maximum-security delivery gate accepts only HTTP routes protected by the
chart-base Authentik browser middleware. Every host must have an identity policy
entry with eight client decisions: `browser`, `native`, `mail`, `dav`, `sync`,
`api`, `webhook`, and `publishing`. A decision has `Kind`, `Status`,
`LoginMethod`, `GroupMapping`, `Revocation`, and `Reason` fields. The browser
must be `supported` with `LoginMethod` `authentik_forward_auth`, a named group
mapping, and a revocation procedure. Every other class must be `excluded` with
a reason. The integration also requires `GroupMapping`, `RevocationMethods`,
and the exact rendered `IdentityMiddleware` name. Configure Authentik to deny
access outside the named group, and revoke both Authentik sessions and any
application credentials when membership is removed.

An exclusion is an operator statement of unsupported use, not a network filter
on an application endpoint. Do not rely on it to prevent a browser user with an
active session from calling that application's API. Maximum mode rejects public
TCP, UDP, TLS, GRPC, Ingress, and IngressRoute resources and rejects native SSO
claims because manifest inspection cannot prove the application's login and
group enforcement. Only the reviewed HTTP middleware chain is accepted. An
approved secondary-login exception is scoped to an application and host, has a
reason, approver, and expiry, and does not exempt the gateway requirement.

| Service or client | Supported route and login | Group and revocation | Exclusions / limits |
| --- | --- | --- | --- |
| GitLab web | HTTPRoute through Authentik browser gateway | Bind the application to a dedicated GitLab users group; remove membership and revoke Authentik and GitLab sessions | Native OIDC cannot currently be attested by the gate. Git SSH, registry clients, API tokens, runners and webhooks are not supported in maximum mode. |
| Hoppscotch app, admin and backend | Browser gateway; the packaged native OIDC configuration requires approved Enterprise licensing and managed stored authentication settings | Separate access and admin groups at Authentik; remove membership and revoke Authentik and application sessions | Community edition does not satisfy this package's OIDC requirement. Shared proxy access to internal APIs is excluded. Non-browser API clients are excluded in maximum mode. |
| Notesnook identity, sync and SSE | Browser gateway only | Dedicated Notesnook access group; remove membership and revoke Authentik and application sessions | Native app sync cannot complete browser forward auth reliably and is excluded in maximum mode. Attachments and Monograph publishing have no route here; publishing is excluded. The configured URLs do not establish an exposed publishing service. |
| Nextcloud | Browser gateway | Dedicated Nextcloud group; remove membership and revoke Authentik and Nextcloud sessions and app passwords | DAV, desktop/mobile sync, public shares and API access are excluded in maximum mode until independently enforced and attested. |
| Stalwart | Browser gateway for an explicitly routed administration UI | Mail administrators group; remove membership and revoke both sessions | SMTP, IMAP and mail clients are excluded in maximum mode; do not expose their ports via a public service. Mailbox isolation remains an application responsibility. |
| Syncthing | Browser gateway for an explicitly routed UI | Household administrators group; revoke browser and application sessions | Device discovery, sync and native clients are excluded in maximum mode. |
| Sure | Browser gateway and application OIDC | Household-specific allowed group; revoke Authentik and Sure sessions | A shared gateway group alone does not isolate households; application membership and data isolation must be configured separately. APIs and external integrations are excluded. |
| SparkyFitness | Browser gateway and application OIDC | Household-specific allowed group; revoke Authentik and application sessions | Group membership alone does not isolate health profiles. Native clients, APIs and external integrations are excluded. |
| Other selected services | Browser gateway where their HTTPRoute carries the managed middleware | A service-specific group and session/credential revocation must be recorded by the operator | All non-browser classes are excluded unless the gate gains independently verified support. A gateway does not replace application authorization or prove tenant isolation. |

Wildcard hosts and routes without a matching exact host contract are rejected in
maximum mode. TLS listeners and certificates must cover each selected hostname,
including nested GitLab registry and Coder workspace hosts. The shared Gateway
must not be treated as evidence that an application enforces household isolation.
