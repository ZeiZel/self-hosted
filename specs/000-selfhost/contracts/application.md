# Контракт пакета и настроек

Целевой формат для 001–014. Пример описывает пакет приложения с необязательным кешем. Значения example.invalid условны. Файл описания хранится отдельно от скачанного архива.

```yaml
apiVersion: selfhost.io/v1alpha1
kind: Application
metadata:
  name: weather-api
  displayName: Weather API
  category: development
  version: 1.2.0
  license: Apache-2.0
spec:
  source:
    type: oci
    url: oci://harbor.example.invalid/team/weather-api
    version: 2.4.0
  deployment:
    namespace: development
    replicas: 1
  settings:
    schema: selfhost/settings.schema.json
  dependencies:
    - capability: postgresql
      mode: shared
      required: true
    - capability: redis
      required: false
      enabledWhen: cache.enabled
  bindings:
    replicas:
      target: /server/replicas
    memoryLimit:
      target: /server/resources/limits/memory
  authentication:
    provider: authentik
    method: oidc
  network:
    ingress: true
    vpn: direct
    mesh: optional
  monitoring:
    enabled: true
    metricsPath: /metrics
    metricsPort: 9090
  backup:
    enabled: true
    retention: 30d
  updates:
    patch: automatic
    minor: approval
    major: manual
```

## Уровни

| Уровень | Обязательства |
|---|---|
| Basic | Неизменённый Helm-чарт, рендер, оценка ресурсов, редактирование values, установка, версия, удаление при соблюдении политик |
| Managed | Сопоставления JSON Pointer, схема настройки, зависимости и явный список интеграций |
| Native | Стандартная обёртка chart-base, встроенные настройки и поддерживаемые политики Selfhost |

В одном пакете допускаются Chart.yaml, Chart.lock, values.yaml, values.schema.json, templates, selfhost.yaml и selfhost/ с settings.schema.json, profiles.yaml, integrations.yaml и иконкой. Для обычного архива описание создаётся рядом в каталоге. Схемы и ресурсы не читаются за пределами корня. Запрещены недоверенные внешние ссылки схем и исполнение скриптов.

## Привязка параметров

```json
{
  "type": "object",
  "properties": {
    "replicas": {"type": "integer", "minimum": 1, "maximum": 20, "default": 1},
    "memoryLimit": {"type": "string", "x-selfhost": {"widget": "memory"}},
    "cache": {"type": "object", "properties": {"enabled": {"type": "boolean", "default": false}}}
  }
}
```

Привязка replicas меняет только /server/replicas. Условие cache.enabled читает булево поле, не выражение shell. Для подключения БД указываются пути для host, port, database, user, способ agent injection и binding отключения встроенной БД. Неподдерживаемое поле возвращает ошибку, а не успешное пустое изменение.

## Обмен с API

| Метод и ресурс v1 | Данные запроса | Результат |
|---|---|---|
| GET /packages и /instances | source, environment, namespace | доступный каталог и экземпляры с происхождением |
| GET /instances/{id}/settings | revision | схема, редактируемые поля, маскированные значения |
| POST /plans | target, action, changes, baseRevision | plan ID, digest, diff, allocations, approvals, blockers |
| POST /operations | plan ID, digest, Idempotency-Key | operation ID или прежняя операция |
| GET /operations/{id} | идентификатор | ход, безопасная диагностика, возможность resume |
| GET /access/effective | subject, resource | источник и срок каждого разрешения |
| POST /access/requests | scope, resource, reason, ttl | состояние запроса согласования |

Субъект операции берётся из проверенной сессии. Идентификатор экземпляра однозначно кодирует полный ключ. Ошибки содержат code, message, field, source и correlation ID. 403 означает отсутствие прав, 409 — конфликт ревизии или блокировки, 422 — невозможный план. Не возвращать значения секретов даже при ошибке.
