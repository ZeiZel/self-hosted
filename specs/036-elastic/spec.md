# 036 · Independent ELK deployment and hybrid logging

Beads `self-hosted-1h1.36` · P1 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

An organization uses Elastic without installing the full Grafana Stack.

## Requirements

- **FR-01.** Remove the logging dependency on monitoring. Offer Elasticsearch, Logstash, Kibana and Elastic Agent. Define the Filebeat transition, retention and edition licensing.
- **FR-02.** Support none, grafana, elastic and hybrid modes. In hybrid mode route security and audit events to Elastic and application logs to Loki. Avoid duplication and preserve full-text search and separate access rights.

## Acceptance criteria and edge cases

Elastic-only mode requires neither Loki nor Grafana. Hybrid events reach only their configured destinations. Disabling either stack leaves the other running.

## Dependencies

[010](../010-deploy-plan/spec.md).
