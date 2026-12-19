# 008 · Сегментация namespace, RBAC и сетевых политик

Beads `self-hosted-1h1.8` · P0 · [Общий контекст](../000-selfhost/spec.md) · [План](plan.md) · [Шаги](tasks.md)

## Сценарий US1

Администратор ограничивает подключения сервисов по назначению.

## Требования

- **FR-01.** Разделить identity, secrets, management, observability, security, ci, workspaces, egress, storage, backup, ai, db и прикладные зоны. Мигрировать DNS, Gateway, PVC и роли по одной зоне с обратным маршрутом.
- **FR-02.** Заменить name и namespace.type на kubernetes.io/metadata.name для выбора namespace. Удалить широкие allowDB и общие разрешения. Ввести default deny, DNS к CoreDNS, адресные пары namespace+pod+port в обе стороны, SA без лишних токенов.

## Приёмка и граничные условия

Приложение с PostgreSQL-доступом получает только требуемый порт и DNS, не получает доступ к Redis и соседней БД. Сохраняются ingress, мониторинг и доступ к секретам по явным правилам.

## Зависимости

можно начинать самостоятельно.
