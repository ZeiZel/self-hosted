# 031 · CoreDNS и опциональный Istio Ambient вместо Consul

Beads `self-hosted-1h1.31` · P1 · [Общий контекст](../000-selfhost/spec.md) · [План](plan.md) · [Шаги](tasks.md)

## Сценарий US1

Домашний кластер работает без mesh, организация включает mTLS в выбранных зонах.

## Требования

- **FR-01.** Удалить ожидания Consul, service_registration, connect-inject, DNS и needs после переноса discovery на Kubernetes Services. Сохранить Calico, Traefik и Gateway API.
- **FR-02.** Включать istiod, ztunnel и при необходимости waypoint для L7, AuthorizationPolicy и Kiali. Проверять совместимость версий CNI и CRD до подключения зон. Переносить по namespace с обратным переключением.

## Приёмка и граничные условия

Отключённый mesh не требует Consul и sidecars. При включении разрешённые приложения доступны, запреты сохраняются. Откат одной зоны не меняет остальные.

## Зависимости

[010](../010-deploy-plan/spec.md), [007](../007-secrets/spec.md), [008](../008-isolation/spec.md).
