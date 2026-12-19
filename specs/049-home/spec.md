# 049 · Домашний профиль и AdGuard Home

Beads `self-hosted-1h1.49` · P2 · [Общий контекст](../000-selfhost/spec.md) · [План](plan.md) · [Шаги](tasks.md)

## Сценарий US1

Владелец сохраняет домашний DNS при обслуживании Kubernetes.

## Требования

- **FR-01.** Добавить AdGuard Home как выбираемый DNS с внутренним UI через Authentik. Разрешить размещение на выделенном узле через Ansible с резервным DNS. Не заменять CoreDNS для svc.cluster.local.
- **FR-02.** Сохранить Glance с RSS, Nextcloud, Vaultwarden, Syncthing, VERT и MeTube. Исключить лишние серверы медиа, PDF и RSS. Настроить локальные группы Family, Parents, Children, Guests и раздельное хранение.

## Приёмка и граничные условия

Home работает без AD и mesh. При потере UI кластера выделенный DNS обслуживает LAN. Внешний открытый рекурсивный DNS запрещён.

## Зависимости

[020](../020-sso/spec.md), [006](../006-profiles/spec.md).
