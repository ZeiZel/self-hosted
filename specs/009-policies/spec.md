# 009 · Security profiles and mandatory delivery controls

Beads `self-hosted-1h1.9` · P0 · [Overview](../000-selfhost/spec.md) · [Plan](plan.md) · [Tasks](tasks.md)

## User story US1

An operator selects a minimal, maximum or custom security profile.

## Requirements

- **FR-01.** Enforce the baseline in the constitution for every profile. Introduce Kyverno in audit mode before enforcing it. Integrate Gitleaks, Trivy, Kubeconform and Cosign verification. Limit exceptions by owner, scope and expiration.
- **FR-02.** Maximum requires MFA, auditing, mTLS in selected zones and an egress allowlist. Offer Falco, Trivy Operator, CrowdSec and Wazuh separately and account for their cost. Flag incomplete profiles when required components are missing.

## Acceptance criteria and edge cases

Expired exceptions do not apply. Custom cannot allow root, plaintext secrets or latest tags. The security audit identifies the resource, rule, remedy and impact of enforcement.

## Dependencies

[007](../007-secrets/spec.md), [008](../008-isolation/spec.md).
