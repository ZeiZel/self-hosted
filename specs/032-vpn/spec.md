# 032 · Remnawave Node и маршрутизация VLESS

Beads `self-hosted-1h1.32` · P1 · [Общий контекст](../000-selfhost/spec.md) · [План](plan.md) · [Шаги](tasks.md)

## Сценарий US1

Оператор направляет отдельные приложения или весь внешний трафик через существующий VLESS.

## Требования

- **FR-01.** Добавить к backend отдельный Node с Xray-core и VLESS outbound через secretRef. Ввести профили, direct, vpn, selective, internal, blocked, маршруты по сервису и домену. Сначала HTTP/SOCKS для поддерживаемых клиентов.
- **FR-02.** Для прозрачного режима выделить управляемый egress gateway с DNS, IPv4/IPv6, Pod/Service CIDR, LAN и исключением адресов управления и самого туннеля. Показать vpn status/test/routes/enable/disable, IP выхода и kill switch.

## Приёмка и граничные условия

При падении VPN защищённый workload не переходит на direct. DNS и доступ к PostgreSQL остаются внутренними. Глобальный режим требует явного выбора и доступного пути возврата.

## Зависимости

[010](../010-deploy-plan/spec.md), [020](../020-sso/spec.md), [008](../008-isolation/spec.md).
