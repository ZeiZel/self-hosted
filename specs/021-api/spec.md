# 021 · Общий Selfhost API и политика операций

Beads `self-hosted-1h1.21` · P1 · [Общий контекст](../000-selfhost/spec.md) · [План](plan.md) · [Шаги](tasks.md)

## Сценарий US1

Оператор использует одинаковые действия из CLI и Headlamp.

## Требования

- **FR-01.** Ввести Go API v1 для каталога, settings, plans, operations, observed state и аудита. Отделить read-only адаптер наблюдения от Ansible executor. Прямые kubectl из CLI и TUI перевести на адаптер.
- **FR-02.** Авторизовать actor, scope, instance и действие. Проверять hash плана, idempotency key и актуальность revision, вести журнал и блокировку на экземпляр. Для Telegram оставить уведомления без управляющих привилегий.

## Приёмка и граничные условия

Два повторных запроса на restart дают одну операцию. Просроченный diff пересчитывается. Чужой namespace недоступен даже при прямом вызове API.

## Зависимости

[010](../010-deploy-plan/spec.md), [020](../020-sso/spec.md).
