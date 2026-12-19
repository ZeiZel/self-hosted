# План 044 · Вывод OpenClaw и режимы n8n и Kestra

[Требования](spec.md) · [Принципы](../../.specify/memory/constitution.md) · [Общие контракты](../000-selfhost/data-model.md)

**Область изменений** — `kubernetes/apps/ai.yaml` · `kubernetes/apps/_others.yaml` · `kubernetes/charts/n8n` · `kubernetes/releases/kestra.yaml.gotmpl`. Пути включают новые модули.

**Предпосылки** — [020](../020-sso/spec.md), [028](../028-redis/spec.md).

## Последовательность

1. Составить отчёт по оставшимся ссылкам OpenClaw и его данным.
2. Привязать зависимости n8n к режиму и размеру worker pool.
3. Разделить права trigger, исполнителя и credentials workflow.

## Совместимость и выпуск

Включать модуль по выбору профиля. При несовместимой редакции показать отсутствующую возможность до изменения инфраструктуры. Откат конфигурации не должен автоматически удалять данные.
