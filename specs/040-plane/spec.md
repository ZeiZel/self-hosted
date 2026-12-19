# 040 · Plane CE and automatic GitLab work item links

Beads `self-hosted-1h1.40` · P1 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

A team migrates from YouTrack, Hub and TeamCity to Plane and GitLab CI.

## Requirements

- **FR-01.** Connect the dependencies of the selected Plane version. Configure GitLab Custom Issue Tracker, project-to-workspace mappings and identifiers such as DEV-142. For CE, implement signed webhooks and Plane API calls through Go or n8n without requiring Pro.
- **FR-02.** Map branch or draft to In Progress, review to In Review, approval to Approved and merge to Done. Comment on CI failures and configure closure without merge. Deduplicate deliveries, reject loops and stale events. Move work items, attachments, users and pipelines before retiring legacy services.

## Acceptance criteria and edge cases

Duplicate webhooks never create duplicate entries. Reject events from unrelated projects. Merge requests link to the right work items. Retain the old archive until migration is confirmed.

## Dependencies

[038](../038-gitlab/spec.md), [039](../039-runners/spec.md).
