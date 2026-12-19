# 029 · Replace MinIO with SeaweedFS or external S3

Beads `self-hosted-1h1.29` · P1 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

An operator provisions isolated buckets and keys for each application.

## Requirements

- **FR-01.** Support single, distributed, ha and external modes. Document master, volumes, filer and the S3 gateway. Retain OpenEBS for PVCs. Define bucket policies for GitLab, Plane, AFFiNE, Kestra, Notesnook, Stoat and backups.
- **FR-02.** Track compatibility for multipart uploads, presigned URLs, path-style access, versioning, lifecycle and restore. Copy data, reconcile counts and checksums, pause writes and switch endpoints reversibly.

## Acceptance criteria and edge cases

Clients cannot read one another's buckets. Incompatible consumers keep their original S3 endpoints. A backup outside the failure domain survives migration.

## Dependencies

[005](../005-resolver/spec.md), [007](../007-secrets/spec.md), [010](../010-deploy-plan/spec.md).
