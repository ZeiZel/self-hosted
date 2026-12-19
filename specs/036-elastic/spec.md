# 036 · Автономный ELK и совместная работа с Grafana

Beads `self-hosted-1h1.36` · P1 · [Общий контекст](../000-selfhost/spec.md) · [План](plan.md) · [Шаги](tasks.md)

## Сценарий US1

Организация выбирает Elastic без установки полного Grafana Stack.

## Требования

- **FR-01.** Снять зависимость logging → monitoring. Выбирать Elasticsearch, Logstash, Kibana и Elastic Agent с явной миграцией Filebeat, retention и учётом лицензии сборки.
- **FR-02.** Поддержать none, grafana, elastic, hybrid. В hybrid явно маршрутизировать security/audit в Elastic и прикладные логи в Loki, избегать дублирования. Сохранить полнотекстовые сценарии и раздельные права.

## Приёмка и граничные условия

ELK-only не требует Loki или Grafana. В hybrid каждое событие попадает только в заданные назначения. Отключение одного стека не останавливает другой.

## Зависимости

[010](../010-deploy-plan/spec.md).
