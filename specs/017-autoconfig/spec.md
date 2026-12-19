# 017 · Autoconfig, размещение и оптимизация

Beads `self-hosted-1h1.17` · P1 · [Общий контекст](../000-selfhost/spec.md) · [План](plan.md) · [Шаги](tasks.md)

## Сценарий US1

Пользователь выбирает автоматическую настройку или закрепляет поля вручную.

## Требования

- **FR-01.** Реализовать minimal, balanced, performance, high-availability, custom. Считать storage, число пользователей, affinity, spread, taints, совместимость CPU, N-1 и headroom. Не менять locked поля.
- **FR-02.** Добавить plan --add/--remove/--upgrade, settings auto, optimize --dry-run. Режимы observe, recommend по умолчанию, auto с границами и cooldown. Рекомендации для stateful учитывать внутренние настройки и пики.

## Приёмка и граничные условия

При нехватке RAM план объясняет, какой узел и ограничение мешают. Заблокированный лимит сохраняется. Без истории auto не уменьшает ресурсы.

## Зависимости

[016](../016-resources/spec.md), [006](../006-profiles/spec.md).
