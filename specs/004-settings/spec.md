# 004 · Typed settings and Helm value bindings

Beads `self-hosted-1h1.4` · P0 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

An owner changes supported settings without editing templates.

## Requirements

- **FR-01.** Read values.schema.json and settings.schema.json. Use x-selfhost for CPU, memory, storage, cron, secret references, groups, pools and connections. Offer a draft schema and YAML editor when a schema is missing.
- **FR-02.** Support settings list, describe, get, set, validate, diff, export and reset. Apply JSON Pointer bindings and check types, ranges, enums, arrays and conditions. Redact sensitive values in every format.

## Acceptance criteria and edge cases

Changing replicas updates /server/replicas in the third-party chart. An unknown path cannot create a fictitious setting. Invalid input leaves the file unchanged.

## Dependencies

[002](../002-manifest/spec.md), [003](../003-instances/spec.md).
