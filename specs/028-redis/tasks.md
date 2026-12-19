# Tasks 028 · Migrate Valkey consumers to Redis 8

Track this work in Beads under `self-hosted-1h1.28`. [Specification](spec.md) · [Plan](plan.md)

- **T001 · US1 · FR-01.** Inventory client versions and persistence requirements.
- **T002 · US1 · FR-02.** Assign consumers to instances with separate ACLs and explicit endpoints.
- **T003 · US1.** Retain old connection references until each consumer switches.
- **T004 · US1.** Include affected instances and retained data in the diff. Record why execution stopped and where it can resume.

See [the acceptance criteria](spec.md#acceptance-criteria-and-edge-cases) before closing the issue. Use `bd` to update status and blockers.
