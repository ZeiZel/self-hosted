# 002 · Формат selfhost.yaml и уровни интеграции

Beads `self-hosted-1h1.2` · P0 · [Общий контекст](../000-selfhost/spec.md) · [План](plan.md) · [Шаги](tasks.md)

## Сценарий US1

Автор описывает приложение один раз для каталога и интерфейсов.

## Требования

- **FR-01.** Описать JSON Schema selfhost.io/v1alpha1 для metadata, spec.source, deployment, settings, dependencies, bindings и integrations. Разделить Basic, Managed и Native по поддерживаемым операциям.
- **FR-02.** Сохранять обычный чарт неизменённым. Разрешить отдельный sidecar-манифест в каталоге, версию формата мигрировать явной командой.

## Приёмка и граничные условия

Для локального каталога без selfhost.yaml читать только name и version из Chart.yaml в kubernetes/catalog/<id>/. Имя совпадает с директорией. Полученный Basic использует source.type local и path `.`. Команда `selfhost apps migrate <id> --to selfhost.io/v1alpha1` выводит кандидат YAML в stdout, не меняет исходный пакет и не исполняет шаблонов. Повтор для v1alpha1 идемпотентен. Неизвестные версии отклоняются. Массовое преобразование старых apps/*.yaml не входит в эту команду.

Чарт без метаданных получает Basic и перечень ограничений. Неизвестный apiVersion или выход пути за границу пакета останавливает импорт.

## Зависимости

[001](../001-catalog/spec.md).
