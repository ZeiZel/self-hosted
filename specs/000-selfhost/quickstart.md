# Целевые сценарии CLI

Команды описывают будущий интерфейс. Не все из них реализованы. Значения адресов условны. Эти примеры не выполняют установку при чтении.

## Принести собственный чарт

```bash
selfhost repos add company oci://harbor.example.invalid/charts
selfhost apps import ./my-chart
selfhost apps inspect my-app
selfhost apps validate my-app
selfhost settings list my-app
selfhost settings auto my-app --strategy balanced
selfhost plan --add my-app
selfhost services install my-app --instance my-app-dev --namespace development
```

Сначала оператор видит черновик с источником и ограничениями. Запуск install требует прав, неизменившегося плана и подтверждения. Без выбранного окружения неоднозначное имя отклоняется.

## Создать пакет из образа

```bash
selfhost apps create weather-api --image harbor.example.invalid/team/weather:1.4.2 --port 8080
selfhost apps validate ./weather-api
selfhost apps package ./weather-api
selfhost apps publish ./weather-api --registry company
```

Мастер запрашивает workload, endpoints, том, зависимости, SSO и egress. Публикация является отдельным действием и не меняет версии работающих экземпляров.

## Работа оператора

```bash
selfhost profile plan home
selfhost resources --service gitlab
selfhost settings describe gitlab
selfhost settings set gitlab webservice.workers 4
selfhost settings diff gitlab
selfhost optimize --dry-run
selfhost access ad status
selfhost access effective i.petrov
selfhost access request postgres --database production --role reader --duration 2h
selfhost vpn status
selfhost updates check
selfhost security report
```

В установщике пользователь переходит от машин к профилю, каталогу, данным, маршрутам, телеметрии, доступам и итоговому diff. В TUI Enter открывает выбранный объект, / фильтрует, ? показывает доступные команды. Сохранение формы не означает одобрение деплоя.

## Передача задачи разработчику

Открыть [карту](../README.md), затем spec.md, plan.md и tasks.md функции. Состояние получать через `bd show <id>`. Доступные задачи показывает `bd ready`. После выбора использовать `bd update <id> --claim`. Разработчик отдельно указывает, что реализовано и какие проверки фактически проводились.
