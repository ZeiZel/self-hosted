# Selfhost · Spec Kit

Эпик `self-hosted-1h1` · [Продукт и пользовательские сценарии](000-selfhost/spec.md) · [Конституция](../.specify/memory/constitution.md)

[Технический план](000-selfhost/plan.md) · [Решения и источники](000-selfhost/research.md) · [Модель](000-selfhost/data-model.md) · [Пример selfhost.yaml и API](000-selfhost/contracts/application.md) · [Сценарии CLI](000-selfhost/quickstart.md) · [Направления](000-selfhost/tasks.md)

Один номер соответствует одной задаче Beads. В каждой папке требования находятся в spec.md, технический план в plan.md, шаги реализации в tasks.md. Порядок задаётся зависимостями, P0 имеет высший приоритет. Наличие спецификации не означает, что функция уже работает.

Для получения статуса используйте `bd show self-hosted-1h1` и `bd ready`. В свежем клоне с настроенным sync.remote сначала выполните `bd bootstrap`. Состояние хранится в Dolt, файл .beads/issues.jsonl является экспортом.

## Каталог, настройки и профили

| Спецификация | Beads | Приоритет | Артефакты | Зависит от |
|---|---|---|---|---|
| [001 · Каталог приложений и строгий импорт старого реестра](001-catalog/spec.md) | `self-hosted-1h1.1` | P0 | [План](001-catalog/plan.md) · [Шаги](001-catalog/tasks.md) | — |
| [002 · Формат selfhost.yaml и уровни интеграции](002-manifest/spec.md) | `self-hosted-1h1.2` | P0 | [План](002-manifest/plan.md) · [Шаги](002-manifest/tasks.md) | 1 |
| [003 · Экземпляры и желаемое состояние в Git](003-instances/spec.md) | `self-hosted-1h1.3` | P0 | [План](003-instances/plan.md) · [Шаги](003-instances/tasks.md) | 1 |
| [004 · Типизированные настройки и сопоставление Helm values](004-settings/spec.md) | `self-hosted-1h1.4` | P0 | [План](004-settings/plan.md) · [Шаги](004-settings/tasks.md) | 2, 3 |
| [005 · Граф зависимостей и БД по запросу](005-resolver/spec.md) | `self-hosted-1h1.5` | P0 | [План](005-resolver/plan.md) · [Шаги](005-resolver/tasks.md) | 2, 3 |
| [006 · Профили установки и каталог лицензий](006-profiles/spec.md) | `self-hosted-1h1.6` | P1 | [План](006-profiles/plan.md) · [Шаги](006-profiles/tasks.md) | 4, 5 |

## Защита, установка и пакеты

| Спецификация | Beads | Приоритет | Артефакты | Зависит от |
|---|---|---|---|---|
| [007 · Секреты и переход на OpenBao](007-secrets/spec.md) | `self-hosted-1h1.7` | P0 | [План](007-secrets/plan.md) · [Шаги](007-secrets/tasks.md) | — |
| [008 · Сегментация namespace, RBAC и сетевых политик](008-isolation/spec.md) | `self-hosted-1h1.8` | P0 | [План](008-isolation/plan.md) · [Шаги](008-isolation/tasks.md) | — |
| [009 · Профили безопасности и обязательные проверки поставки](009-policies/spec.md) | `self-hosted-1h1.9` | P0 | [План](009-policies/plan.md) · [Шаги](009-policies/tasks.md) | 7, 8 |
| [010 · Единый план развёртывания через Ansible и Helmfile](010-deploy-plan/spec.md) | `self-hosted-1h1.10` | P0 | [План](010-deploy-plan/plan.md) · [Шаги](010-deploy-plan/tasks.md) | 4, 5, 8 |
| [011 · Источники Local, Helm, OCI, Git и фиксация версий](011-sources/spec.md) | `self-hosted-1h1.11` | P1 | [План](011-sources/plan.md) · [Шаги](011-sources/tasks.md) | 2, 7 |
| [012 · Безопасный импорт сторонних чартов](012-import/spec.md) | `self-hosted-1h1.12` | P0 | [План](012-import/plan.md) · [Шаги](012-import/tasks.md) | 11, 9 |
| [013 · Генератор приложения из образа и публикация в Harbor](013-scaffold/spec.md) | `self-hosted-1h1.13` | P1 | [План](013-scaffold/plan.md) · [Шаги](013-scaffold/tasks.md) | 12, 4 |
| [014 · Управление жизненным циклом релизов](014-lifecycle/spec.md) | `self-hosted-1h1.14` | P1 | [План](014-lifecycle/plan.md) · [Шаги](014-lifecycle/tasks.md) | 10, 12 |

## Ресурсы и TUI

| Спецификация | Beads | Приоритет | Артефакты | Зависит от |
|---|---|---|---|---|
| [015 · Инвентаризация серверов и пулы узлов](015-inventory/spec.md) | `self-hosted-1h1.15` | P0 | [План](015-inventory/plan.md) · [Шаги](015-inventory/tasks.md) | 3 |
| [016 · Расчёт памяти и CPU по сервисам до и после установки](016-resources/spec.md) | `self-hosted-1h1.16` | P0 | [План](016-resources/plan.md) · [Шаги](016-resources/tasks.md) | 15, 5 |
| [017 · Autoconfig, размещение и оптимизация](017-autoconfig/spec.md) | `self-hosted-1h1.17` | P1 | [План](017-autoconfig/plan.md) · [Шаги](017-autoconfig/tasks.md) | 16, 6 |
| [018 · Ремонт мониторинга Bubble Tea и сценарии навигации](018-monitor-tui/spec.md) | `self-hosted-1h1.18` | P1 | [План](018-monitor-tui/plan.md) · [Шаги](018-monitor-tui/tasks.md) | 16 |
| [019 · Пошаговая установка и формы сервиса в TUI](019-wizard/spec.md) | `self-hosted-1h1.19` | P1 | [План](019-wizard/plan.md) · [Шаги](019-wizard/tasks.md) | 12, 17 |

## Идентификация, управление и доступ

| Спецификация | Beads | Приоритет | Артефакты | Зависит от |
|---|---|---|---|---|
| [020 · Единый вход Authentik и интеграции приложений](020-sso/spec.md) | `self-hosted-1h1.20` | P0 | [План](020-sso/plan.md) · [Шаги](020-sso/tasks.md) | 7, 8 |
| [021 · Общий Selfhost API и политика операций](021-api/spec.md) | `self-hosted-1h1.21` | P1 | [План](021-api/plan.md) · [Шаги](021-api/tasks.md) | 10, 20 |
| [022 · Headlamp и плагин Selfhost](022-headlamp/spec.md) | `self-hosted-1h1.22` | P1 | [План](022-headlamp/plan.md) · [Шаги](022-headlamp/tasks.md) | 17, 21 |
| [023 · OpenCost, VPA и Goldilocks внутри Headlamp](023-cost/spec.md) | `self-hosted-1h1.23` | P2 | [План](023-cost/plan.md) · [Шаги](023-cost/tasks.md) | 22, 35 |
| [024 · Active Directory, LDAP и локальные группы](024-directory/spec.md) | `self-hosted-1h1.24` | P1 | [План](024-directory/plan.md) · [Шаги](024-directory/tasks.md) | 20 |
| [025 · Матрица прав, роли и фактический доступ](025-access/spec.md) | `self-hosted-1h1.25` | P1 | [План](025-access/plan.md) · [Шаги](025-access/tasks.md) | 21, 24 |
| [026 · Интерфейс управления AD и доступами](026-access-ui/spec.md) | `self-hosted-1h1.26` | P1 | [План](026-access-ui/plan.md) · [Шаги](026-access-ui/tasks.md) | 22, 25 |
| [027 · Временные права, аудит и отзыв доступов](027-jit/spec.md) | `self-hosted-1h1.27` | P1 | [План](027-jit/plan.md) · [Шаги](027-jit/tasks.md) | 25 |

## Инфраструктура и эксплуатация

| Спецификация | Beads | Приоритет | Артефакты | Зависит от |
|---|---|---|---|---|
| [028 · Миграция Valkey на Redis 8](028-redis/spec.md) | `self-hosted-1h1.28` | P1 | [План](028-redis/plan.md) · [Шаги](028-redis/tasks.md) | 10, 5, 7 |
| [029 · Замена MinIO на SeaweedFS и внешний S3](029-s3/spec.md) | `self-hosted-1h1.29` | P1 | [План](029-s3/plan.md) · [Шаги](029-s3/tasks.md) | 10, 5, 7 |
| [030 · CloudBeaver Community вместо Bytebase](030-cloudbeaver/spec.md) | `self-hosted-1h1.30` | P1 | [План](030-cloudbeaver/plan.md) · [Шаги](030-cloudbeaver/tasks.md) | 10, 25 |
| [031 · CoreDNS и опциональный Istio Ambient вместо Consul](031-mesh/spec.md) | `self-hosted-1h1.31` | P1 | [План](031-mesh/plan.md) · [Шаги](031-mesh/tasks.md) | 10, 7, 8 |
| [032 · Remnawave Node и маршрутизация VLESS](032-vpn/spec.md) | `self-hosted-1h1.32` | P1 | [План](032-vpn/plan.md) · [Шаги](032-vpn/tasks.md) | 10, 20, 8 |
| [033 · Резервирование, восстановление и независимая копия](033-backup/spec.md) | `self-hosted-1h1.33` | P1 | [План](033-backup/plan.md) · [Шаги](033-backup/tasks.md) | 10, 29 |
| [034 · Renovate, окна обновлений и откат](034-updates/spec.md) | `self-hosted-1h1.34` | P1 | [План](034-updates/plan.md) · [Шаги](034-updates/tasks.md) | 11, 14, 33, 39 |
| [035 · Отдельный Grafana Stack и профилирование](035-grafana/spec.md) | `self-hosted-1h1.35` | P1 | [План](035-grafana/plan.md) · [Шаги](035-grafana/tasks.md) | 10 |
| [036 · Автономный ELK и совместная работа с Grafana](036-elastic/spec.md) | `self-hosted-1h1.36` | P1 | [План](036-elastic/plan.md) · [Шаги](036-elastic/tasks.md) | 10 |
| [037 · Проверки доступности, событийное масштабирование и сеть устройств](037-operations/spec.md) | `self-hosted-1h1.37` | P2 | [План](037-operations/plan.md) · [Шаги](037-operations/tasks.md) | 10, 20 |

## Разработка и CI

| Спецификация | Beads | Приоритет | Артефакты | Зависит от |
|---|---|---|---|---|
| [038 · GitLab CE, хранилище и конфигурация компонентов](038-gitlab/spec.md) | `self-hosted-1h1.38` | P1 | [План](038-gitlab/plan.md) · [Шаги](038-gitlab/tasks.md) | 20, 28, 29 |
| [039 · Пулы GitLab Runner и бюджет каждого CI-задания](039-runners/spec.md) | `self-hosted-1h1.39` | P1 | [План](039-runners/plan.md) · [Шаги](039-runners/tasks.md) | 17, 38 |
| [040 · Plane CE и автоматическая связь задач с GitLab](040-plane/spec.md) | `self-hosted-1h1.40` | P1 | [План](040-plane/plan.md) · [Шаги](040-plane/tasks.md) | 38, 39 |
| [041 · Backstage, Coder и Harbor](041-dev-portal/spec.md) | `self-hosted-1h1.41` | P2 | [План](041-dev-portal/plan.md) · [Шаги](041-dev-portal/tasks.md) | 20, 38 |
| [042 · SonarQube Community Build, Dependency-Track и DefectDojo](042-dev-security/spec.md) | `self-hosted-1h1.42` | P2 | [План](042-dev-security/plan.md) · [Шаги](042-dev-security/tasks.md) | 39, 9 |
| [043 · Flipt и Hoppscotch](043-dev-tools/spec.md) | `self-hosted-1h1.43` | P2 | [План](043-dev-tools/plan.md) · [Шаги](043-dev-tools/tasks.md) | 38, 6 |

## Автоматизация и AI

| Спецификация | Beads | Приоритет | Артефакты | Зависит от |
|---|---|---|---|---|
| [044 · Вывод OpenClaw и режимы n8n и Kestra](044-automation/spec.md) | `self-hosted-1h1.44` | P1 | [План](044-automation/plan.md) · [Шаги](044-automation/tasks.md) | 20, 28 |
| [045 · LiteLLM и внешние узлы инференса](045-models/spec.md) | `self-hosted-1h1.45` | P1 | [План](045-models/plan.md) · [Шаги](045-models/tasks.md) | 25 |
| [046 · Персональный MCP через ContextForge](046-mcp/spec.md) | `self-hosted-1h1.46` | P1 | [План](046-mcp/plan.md) · [Шаги](046-mcp/tasks.md) | 25, 27 |
| [047 · Подключение GitLab, Plane, AFFiNE и n8n к MCP и AI](047-ai-connectors/spec.md) | `self-hosted-1h1.47` | P1 | [План](047-ai-connectors/plan.md) · [Шаги](047-ai-connectors/tasks.md) | 40, 44, 45, 46 |

## Домашний и прикладной каталог

| Спецификация | Beads | Приоритет | Артефакты | Зависит от |
|---|---|---|---|---|
| [048 · Коммуникация, AFFiNE и файловые сервисы](048-collaboration/spec.md) | `self-hosted-1h1.48` | P2 | [План](048-collaboration/plan.md) · [Шаги](048-collaboration/tasks.md) | 20, 28, 29 |
| [049 · Домашний профиль и AdGuard Home](049-home/spec.md) | `self-hosted-1h1.49` | P2 | [План](049-home/plan.md) · [Шаги](049-home/tasks.md) | 20, 6 |
| [050 · Sure для личного бюджета](050-sure/spec.md) | `self-hosted-1h1.50` | P2 | [План](050-sure/plan.md) · [Шаги](050-sure/tasks.md) | 49 |
| [051 · SparkyFitness в некоммерческом профиле](051-fitness/spec.md) | `self-hosted-1h1.51` | P2 | [План](051-fitness/plan.md) · [Шаги](051-fitness/tasks.md) | 49 |
| [052 · Перевод оставшегося реестра на общий формат](052-catalog-migration/spec.md) | `self-hosted-1h1.52` | P2 | [План](052-catalog-migration/plan.md) · [Шаги](052-catalog-migration/tasks.md) | 13, 19, 30, 31, 40, 44, 48 |
