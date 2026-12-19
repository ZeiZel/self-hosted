# 034 · Renovate, окна обновлений и откат

Beads `self-hosted-1h1.34` · P1 · [Общий контекст](../000-selfhost/spec.md) · [План](plan.md) · [Шаги](tasks.md)

## Сценарий US1

Оператор отслеживает версии чартов и образов и выбирает расписание.

## Требования

- **FR-01.** Описать Renovate managers для Helm values, apps YAML и gotmpl. Поддержать cron, timezone, minimum age, запреты, настройки на сервис, security-only и команды updates check/apply/schedule/history/rollback.
- **FR-02.** GitLab scheduled pipeline открывает MR, CI проверяет политику, план и подписи. Автоматизировать только разрешённые patch stateless. Для GitLab, identity, БД и major требовать одобрение и backup. Уведомлять через Telegram.

## Приёмка и граничные условия

Обновление образа видно независимо от версии чарта. Вне окна деплоя изменений нет. Сбой health не вызывает слепой откат несовместимых схем БД.

## Зависимости

[011](../011-sources/spec.md), [014](../014-lifecycle/spec.md), [033](../033-backup/spec.md), [039](../039-runners/spec.md).
