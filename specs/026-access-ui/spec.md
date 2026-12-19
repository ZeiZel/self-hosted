# 026 · Интерфейс управления AD и доступами

Beads `self-hosted-1h1.26` · P1 · [Общий контекст](../000-selfhost/spec.md) · [План](plan.md) · [Шаги](tasks.md)

## Сценарий US1

Администратор меняет группы и роли через Headlamp, CLI или TUI.

## Требования

- **FR-01.** Добавить Users, Groups, AD/LDAP, Roles, Permissions Matrix, Service Accounts, Database, MCP, Requests, Sessions и Audit. В карточке показать источник, MFA, department, группы и effective permissions.
- **FR-02.** Команды access users/groups, ad test/status/sync, matrix, effective, sessions и audit используют общий API. Перед массовым назначением показать влияние на пользователей, конфликты и срок. Недоступную запись AD отмечать read-only.

## Приёмка и граничные условия

Группа Backend даёт роль только в проекте Alpha. UI и CLI показывают одинаковый источник. Изменение членства вне делегированной OU отклоняется сервером.

## Зависимости

[022](../022-headlamp/spec.md), [025](../025-access/spec.md).
