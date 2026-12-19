# 029 · Замена MinIO на SeaweedFS и внешний S3

Beads `self-hosted-1h1.29` · P1 · [Общий контекст](../000-selfhost/spec.md) · [План](plan.md) · [Шаги](tasks.md)

## Сценарий US1

Оператор предоставляет приложениям раздельные buckets и ключи.

## Требования

- **FR-01.** Поддержать single, distributed, ha и external. Описать master, volumes, filer и S3 gateway. Оставить OpenEBS для PVC. Создавать отдельные IAM-политики на бакеты GitLab, Plane, AFFiNE, Kestra, Notesnook, Stoat и копии.
- **FR-02.** Составить матрицу multipart, presigned URL, path-style, версий, lifecycle и restore. Перенос с копированием, сверкой количества и контрольных сумм, паузой записи и обратимым переключением endpoint.

## Приёмка и граничные условия

Чужой bucket недоступен. Несовместимый клиент остаётся на прежнем S3 до решения. Резервная копия вне отказового домена не удаляется.

## Зависимости

[010](../010-deploy-plan/spec.md), [005](../005-resolver/spec.md), [007](../007-secrets/spec.md).
