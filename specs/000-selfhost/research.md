# Решения и границы поддержки

Версии и лицензии относятся к выбираемой редакции. Для каждого пакета сохраняется источник, версия, лицензия, право коммерческого использования и поддержка SSO. Решения ниже заменяют более ранние варианты обсуждения. Они не означают, что миграция уже выполнена.

## Технологические решения

| Область | Выбор и ограничение |
|---|---|
| Оператор | Go, Cobra, Bubble Tea и единый API. [Headlamp](https://headlamp.dev/) с расширением Selfhost, Glance как пользовательская страница, Backstage для разработчиков. GPUI не входит в этот этап. Devtron вывести после инвентаризации нужных функций |
| Секреты | [Vault использует BUSL](https://github.com/hashicorp/vault/blob/main/LICENSE). Целевой OSS-провайдер — [OpenBao](https://openbao.org/), существующий внешний Vault доступен как интеграция |
| Данные | [Redis 8 под AGPLv3](https://redis.io/legal/licenses/) вместо Valkey. [GitLab не поддерживает Redis Cluster](https://docs.gitlab.com/install/requirements/). Режим выбирается по потребителю. PostgreSQL, MongoDB, MySQL, RabbitMQ, ClickHouse и Supabase только по графу |
| Хранение | [SeaweedFS S3](https://github.com/seaweedfs/seaweedfs/wiki/Amazon-S3-API) вместо MinIO, OpenEBS для PVC. Внешний S3 возможен. Отдельные ACL на artifacts, LFS, uploads, packages, assets и backups |
| Управление БД | CloudBeaver CE вместо Bytebase. [Reverse proxy authentication](https://dbeaver.com/docs/cloudbeaver/Reverse-proxy-header-authentication/) позволяет передать пользователя и команды. [Поддержка драйверов](https://dbeaver.com/docs/cloudbeaver/Server-Architecture/) зависит от редакции. SQL-роли обеспечиваются сервером БД |
| Сеть | Kubernetes Services и CoreDNS для обнаружения. [Istio Ambient](https://istio.io/latest/docs/ambient/architecture/data-plane/) опционален вместо Consul. Calico и Traefik остаются. [Remnawave Node с Xray](https://docs.rw/learn-en/server-routing/) подключает VLESS. Внешний Pangolin и приватный Headscale решают отдельные задачи |
| Телеметрия | Независимые ELK и Grafana/Prometheus/Loki. [Alloy вместо Promtail](https://grafana.com/docs/loki/latest/send-data/promtail/), Pyroscope для профилирования, Tempo по желанию. Loki и Elastic различаются полнотекстовым поиском. [OpenCost для Headlamp](https://headlamp.dev/blog/2024/08/08/opencost-plugin/) расширяется совместно с VPA и Goldilocks |
| Разработка | GitLab CE и Runner вместо TeamCity. Plane CE вместо YouTrack. Hub выводится после переноса пользователей. Harbor, Coder, Backstage, Renovate, SonarQube Community Build, Dependency-Track, DefectDojo, Hoppscotch и Flipt подключаются по отдельности. [Flipt v2](https://github.com/flipt-io/flipt/blob/v2/LICENSE) имеет FCL, учитываем это в oss-only |
| Коммуникация | Stoat и Stalwart, Listmonk только для рассылок. AFFiNE для документации. Сохранить Notesnook, Penpot, Excalidraw, Nextcloud для файлов и Syncthing. Не добавлять дополнительные офисные и коммуникационные системы |
| Автоматизация | Удалить OpenClaw. [n8n](https://github.com/n8n-io/n8n/blob/master/LICENSE.md) сохраняется с указанием лицензии, [queue mode](https://docs.n8n.io/hosting/scaling/queue-mode/) требует workers. Kestra остаётся. Модели размещаются вне основного кластера |
| Дом | AdGuard Home, RSS в Glance, [Sure с Authentik](https://github.com/we-promise/sure/blob/main/docs/hosting/oidc.md), [SparkyFitness](https://github.com/CodeWithCJ/SparkyFitness/blob/main/LICENSE) с ограничением коммерческого использования. Vaultwarden, VERT, MeTube и прочие существующие приложения сохраняются по выбору |

Из расширения исключены Forgejo, Flagsmith, CloudNativePG, Beszel, отдельный обязательный sing-box, Actual Budget, дополнительный домашний медиастек, ERP, HR, CRM и ITSM. Профиль business обозначает набор существующих инструментов организации. Новые корпоративные системы учёта в него не входят.

## Идентификация и AI

[LDAP source Authentik](https://docs.goauthentik.io/users-sources/sources/protocols/ldap/) синхронизирует пользователей и группы в Authentik. Изменение состава групп AD требует [делегированного права](https://learn.microsoft.com/en-us/windows-server/identity/ad-ds/manage/delegation-control-wizard) и отдельного управляемого коннектора. Для локального профиля достаточно групп Authentik. Entra ID, FreeIPA и Samba AD остаются возможными дальнейшими источниками.

| Цель | Вход и делегация |
|---|---|
| GitLab | [OIDC](https://docs.gitlab.com/administration/auth/oidc/), персональный OAuth. [MCP](https://docs.gitlab.com/user/model_context_protocol/mcp_server/) требует совместимой версии |
| Plane | [OIDC](https://developers.plane.so/self-hosting/govern/oidc-sso) и [штатный GitLab](https://developers.plane.so/self-hosting/govern/integrations/gitlab) зависят от редакции. Для CE предусмотрены webhooks и [MCP с персональным токеном](https://developers.plane.so/dev-tools/mcp-server) |
| AFFiNE | [OIDC](https://docs.affine.pro/self-host-affine/administer/oauth-2-0) и [BYOK рабочего пространства](https://docs.affine.pro/self-host-affine/administer/ai) не заменяют проверки ACL документа |
| n8n | [Ограничения SSO](https://n8n.io/pricing/) и [публикация инструментов](https://docs.n8n.io/advanced-ai/accessing-n8n-mcp-server/). Учитывать полномочия сохранённых credentials workflow |
| Stoat и Stalwart | Поддержку команд и устройств проверять на выбранной версии. [Stalwart OIDC](https://stalw.art/docs/auth/directories/oidc/) и отдельные почтовые протоколы описывать раздельно |
| Шлюзы | [LiteLLM](https://docs.litellm.ai/docs/simple_proxy) предоставляет API моделей. [ContextForge OAuth](https://ibm.github.io/mcp-context-forge/architecture/oauth-design/) — кандидат для делегации. Условие внедрения — изоляция при смене email и отзыв разрешений. [MCP запрещает небезопасную передачу токенов](https://modelcontextprotocol.io/specification/latest/basic/security_best_practices) |

## Пакеты и обновления

Helm [допускает схему значений](https://helm.sh/docs/topics/charts/) и [фиксацию OCI digest](https://helm.sh/docs/topics/registries/). Не принимать недоверенные [шаблоны Helmfile с exec](https://helmfile.readthedocs.io/en/latest/templating/). Учесть [удаление при installed=false](https://helmfile.readthedocs.io/en/latest/configuration/) и отдельную судьбу [ресурсов hooks](https://helm.sh/docs/topics/charts_hooks/). Проверять содержимое пакета до публикации и повторно при смене lock.

[Renovate](https://docs.renovatebot.com/modules/manager/helm-values/) обновляет декларации через MR. [Расписание GitLab CI](https://docs.gitlab.com/ci/pipelines/schedules/) запускает процесс в заданной временной зоне. Обновление графа версий не означает разрешение на deployment.
