# Implementation plan 001 · Catalog

[Specification](spec.md) · [Constitution](../../.specify/memory/constitution.md)

Extract the loader from cli/internal/commands/services.go into cli/internal/catalog. Accept a root directory argument so callers can isolate catalog trees. Use the existing yaml.v3 dependency and Go standard library. Compare complete normalized YAML nodes and preserve source paths. Reject paths that escape a package root.

Keep loadAppRegistry as the adapter for existing commands. Register apps list in cli/internal/commands/root.go. Accept local, helm, oci, git and image source types. Treat references as data during discovery. Do not render templates, download artifacts or contact external services.

On conflict, stop before persisting any state. Preserve the original YAML files so the migration remains reversible.
