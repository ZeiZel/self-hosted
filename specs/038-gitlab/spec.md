# 038 · GitLab CE, хранилище и конфигурация компонентов

Beads `self-hosted-1h1.38` · P1 · [Общий контекст](../000-selfhost/spec.md) · [План](plan.md) · [Шаги](tasks.md)

## Сценарий US1

Команда задаёт параметры GitLab независимо от CI-пулов.

## Требования

- **FR-01.** Описать Webservice replicas/Puma workers, Sidekiq queues/concurrency, GitLab Shell, Gitaly CPU/RAM/PVC, PostgreSQL, Redis HA, S3 для LFS, uploads, artifacts, packages и backups. Выбирать встроенный registry или Harbor.
- **FR-02.** Включить OIDC Authentik, routes Gateway API, группы, protected branches, timeout и retention. Учитывать текущий chart 8.8.2, обязательные ступени обновления и обратимость данных. Согласовать удаление gitlab-ingress с self-hosted-qd2.4.

## Приёмка и граничные условия

Изменение Sidekiq не меняет CI. План показывает память всех компонентов и отдельный диск Gitaly. Неизвестная совместимость версий блокирует переключение.

## Зависимости

[020](../020-sso/spec.md), [028](../028-redis/spec.md), [029](../029-s3/spec.md).
