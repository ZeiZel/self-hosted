# 035 · Independent Grafana Stack and continuous profiling

Beads `self-hosted-1h1.35` · P1 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

An operator uses metrics, logs and profiles without installing Elastic.

## Requirements

- **FR-01.** Allow independent selection of Grafana, Prometheus, Loki, Alertmanager, Alloy, Pyroscope and optional Tempo. Migrate Promtail to Alloy without duplicate ingestion. Configure retention and cross-links by service labels.
- **FR-02.** Connect kube-state-metrics, cAdvisor, node exporter, ServiceMonitor rules and minimal Prometheus for analytics. Distinguish missing data from zero. Enable profiles according to runtime support and access policy.

## Acceptance criteria and edge cases

Charts, memory history and alerts work without Elastic. Disabling profiling preserves logs. Show required profiling privileges before installation.

## Dependencies

[010](../010-deploy-plan/spec.md).
