# 045 · LiteLLM and external inference nodes

Beads `self-hosted-1h1.45` · P1 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

A user selects a model within personal quotas and data policy.

## Requirements

- **FR-01.** Expose an OpenAI-compatible endpoint for internal Ollama, vLLM, llama.cpp and embedding services on separate nodes and for approved external APIs. Bind credentials to subject, application and project. Support budgets and rate limits.
- **FR-02.** Use explicit allowlists for public data. Keep internal and confidential data on internal nodes. Reject restricted data and disable sensitive prompt logging. Support direct or Remnawave routing with no external fallback on failure.

## Acceptance criteria and edge cases

Failure cannot redirect private data externally. A user exhausting their quota does not block others. Installing the gateway neither downloads model weights nor reserves GPUs in the main cluster.

## Dependencies

[025](../025-access/spec.md).
