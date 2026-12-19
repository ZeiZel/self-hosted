# План 039 · Пулы GitLab Runner и бюджет каждого CI-задания

[Требования](spec.md) · [Принципы](../../.specify/memory/constitution.md) · [Общие контракты](../000-selfhost/data-model.md)

**Область изменений** — `kubernetes/catalog/gitlab` · `kubernetes/releases/gitlab.yaml.gotmpl` · `ansible/roles/apps/tasks/infrastructure/gitlab.yml` · `cli/internal/planner`. Пути включают новые модули.

**Предпосылки** — [017](../017-autoconfig/spec.md), [038](../038-gitlab/spec.md).

## Последовательность

1. Сопоставить manager, runner и job с настройками параллелизма.
2. Рассчитать pod с helper, service-контейнерами и локальным диском.
3. Добавить отдельные квоты и защищённые теги deploy.

## Совместимость и выпуск

Включать модуль по выбору профиля. При несовместимой редакции показать отсутствующую возможность до изменения инфраструктуры. Откат конфигурации не должен автоматически удалять данные.
