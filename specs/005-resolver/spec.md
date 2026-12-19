# 005 · Граф зависимостей и БД по запросу

Beads `self-hosted-1h1.5` · P0 · [Общий контекст](../000-selfhost/spec.md) · [План](plan.md) · [Шаги](tasks.md)

## Сценарий US1

Оператор устанавливает только зависимости выбранных приложений.

## Требования

- **FR-01.** Отделить Chart.yaml dependencies от needs и возможностей postgresql, redis, s3, smtp, oidc, secrets, metrics, tracing, vpn, mcp и openai-compatible. Разрешать optional и enabledWhen без исполнения кода.
- **FR-02.** Строить детерминированный DAG с проверкой namespace, версий, режимов auto/shared/dedicated/external и явным отключением bundled БД. Генерировать отдельные базы, роли и grants. Показывать цепочку циклов и конфликтов.

## Приёмка и граничные условия

Для Nextcloud без других потребителей не планируются MongoDB, RabbitMQ и ClickHouse. Внешняя БД не расходует RAM кластера. Последний удалённый потребитель оставляет БД в списке unused.

## Зависимости

[002](../002-manifest/spec.md), [003](../003-instances/spec.md).
