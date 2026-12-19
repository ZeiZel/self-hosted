# 039 · Пулы GitLab Runner и бюджет каждого CI-задания

Beads `self-hosted-1h1.39` · P1 · [Общий контекст](../000-selfhost/spec.md) · [План](plan.md) · [Шаги](tasks.md)

## Сценарий US1

Тимлид раздельно ограничивает параллелизм и ресурсы сборок.

## Требования

- **FR-01.** Согласовать install=false и регистрацию. Выбрать управляемый отдельный release или внешний Runner. Описать small, standard, heavy, security, deploy, optional gpu. Учитывать manager replicas, concurrent, limit, tags, protected и node pool.
- **FR-02.** Задавать CPU, RAM, ephemeral-storage requests/limits для build, helper и services, PVC и S3 cache отдельно. Запретить privileged по умолчанию. Считать максимум одновременных pod по всем менеджерам и квотам.

## Приёмка и граничные условия

Четыре задания по 4 Gi с диском 20 Gi показывают 16 Gi памяти и 80 Gi временного места плюс helper и services. Повторный запуск не регистрирует дубликат. Deploy недоступен недоверенным веткам.

## Зависимости

[017](../017-autoconfig/spec.md), [038](../038-gitlab/spec.md).
