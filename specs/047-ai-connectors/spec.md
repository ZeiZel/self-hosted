# 047 · Connect GitLab, Plane, AFFiNE and n8n to MCP and AI

Beads `self-hosted-1h1.47` · P1 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

A developer follows a work item through its documentation, branch and merge request in one authenticated session.

## Requirements

- **FR-01.** Use GitLab's supported MCP server or an API adapter for older releases. Connect Plane CE over stdio with a personal token. Check each user's access to each AFFiNE document independently of the workspace model key (BYOK). Limit the adapter to read-only access where necessary.
- **FR-02.** Restrict n8n to approved workflows and their credentials. Display grants, available models and tools, confirmations and revocation controls. Mark a tool unavailable when the service cannot delegate the user's authority. Require approval before enabling a custom MCP server.

## Acceptance criteria and edge cases

Each step from work item to document to branch to merge request checks the user's permissions. An inaccessible document never enters the model context. OAuth failure cannot trigger a fallback to a shared account.

## Dependencies

[040](../040-plane/spec.md), [044](../044-automation/spec.md), [045](../045-models/spec.md), [046](../046-mcp/spec.md).
