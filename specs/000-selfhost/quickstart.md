# Target CLI workflows

These examples describe the planned interface. Some commands are still pending. Addresses are illustrative. Reading this guide does not deploy anything.

## Import your own chart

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

The operator first sees a draft with the source and limitations. Installation requires authorization, an unchanged plan and confirmation. Reject ambiguous application names when no environment is selected.

## Create a package from an image

```bash
selfhost apps create weather-api --image harbor.example.invalid/team/weather:1.4.2 --port 8080
selfhost apps validate ./weather-api
selfhost apps package ./weather-api
selfhost apps publish ./weather-api --registry company
```

The wizard asks for the workload, endpoints, volume, dependencies, SSO and egress. Publication is a separate action and leaves running instance versions unchanged.

## Operator workflows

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

The installer moves from machines to profiles, catalog, data, routing, telemetry, access and the final diff. In the TUI, Enter opens the selected object, / filters the list and ? displays available commands. Saving a form does not authorize deployment.

## Developer handoff

Open the [index](../README.md), then read spec.md, plan.md and tasks.md for the feature. Use `bd show <id>` to inspect status and `bd ready` to find available work. Claim a selected issue with `bd update <id> --claim`. Report implementation progress and the checks actually performed separately.
