# 042 · SonarQube Community Build, Dependency-Track and DefectDojo

Beads `self-hosted-1h1.42` · P2 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

An engineer ties code quality and supply chain risk to an exact commit.

## Requirements

- **FR-01.** Provide independent installations and GitLab CI templates. Associate reports with project and SHA, send CycloneDX SBOMs to Dependency-Track and import approved findings into DefectDojo.
- **FR-02.** Scope credentials per project and deduplicate repeated submissions. Configure thresholds and expiring exceptions. Document Community limitations for branches and merge requests.

## Acceptance criteria and edge cases

Running a pipeline again does not duplicate findings. Disabled tools never block CI. A failed mandatory analyzer cannot appear as a clean report.

## Dependencies

[009](../009-policies/spec.md), [039](../039-runners/spec.md).
