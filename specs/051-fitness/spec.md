# 051 · SparkyFitness for noncommercial use

Beads `self-hosted-1h1.51` · P2 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

A home user tracks nutrition and workouts.

## Requirements

- **FR-01.** Integrate CodeWithCJ/SparkyFitness at a pinned version with OIDC, separate profiles and minimum database privileges. Record the noncommercial license and require permission from the rights holder for commercial use.
- **FR-02.** Restrict health data routes, encrypt backups and disable external AI, MCP and content logging by default. Exclude automatic enrollment in corporate full and oss-only profiles.

## Acceptance criteria and edge cases

Other household members' profiles require explicit permission. Block commercial installation without evidence of authorization. The diary works with AI disabled.

## Dependencies

[049](../049-home/spec.md).
