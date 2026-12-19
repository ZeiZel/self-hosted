# 048 · Communication, AFFiNE and file services

Beads `self-hosted-1h1.48` · P2 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

An organization selects existing collaboration tools without installing redundant systems.

## Requirements

- **FR-01.** Retain Stoat, Stalwart, AFFiNE, Notesnook, Penpot, Excalidraw, Nextcloud for files and Syncthing. Offer Listmonk only by explicit selection for mailing lists through restricted SMTP. Document SSO clients and data permissions.
- **FR-02.** Supply settings schemas, backup scopes and actual dependencies. Check MongoDB and S3 for Notesnook, RabbitMQ for Stoat, mail client protocols and AFFiNE access. Exclude Talk, extra wikis and office suites.

## Acceptance criteria and edge cases

Nextcloud does not deploy chat or a collaborative office suite. Opting out of mailing lists excludes Listmonk. Send privileges cannot grant access to another person's mailbox.

## Dependencies

[020](../020-sso/spec.md), [028](../028-redis/spec.md), [029](../029-s3/spec.md).
