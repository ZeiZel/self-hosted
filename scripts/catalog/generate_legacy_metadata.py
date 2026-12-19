#!/usr/bin/env python3
"""Create non-destructive catalog metadata for authoritative legacy releases."""
import argparse
import json
import os
import re
import sys
from pathlib import Path
import yaml

NAME = re.compile(r"^[a-z0-9](?:[-a-z0-9]*[a-z0-9])?$")
REPLACEMENTS = {"consul": "kubernetes-discovery", "vault": "openbao", "valkey": "redis", "minio": "s3", "bytebase": "cloudbeaver"}


def main():
    p = argparse.ArgumentParser()
    p.add_argument("--kubernetes-path", required=True)
    p.add_argument("--write", action="store_true")
    p.add_argument("--refresh-links", action="store_true", help="Refresh fields derived from legacy releases while retaining operator settings")
    args = p.parse_args()
    root = Path(args.kubernetes_path).resolve()
    legacy = {}
    for file in sorted((root / "apps").glob("*.yaml")):
        data = yaml.safe_load(file.read_text(encoding="utf-8-sig")) or {}
        for name, entry in (data.get("apps") or {}).items():
            if name in legacy and legacy[name] != entry:
                raise ValueError("Conflicting registry declarations for " + name)
            legacy[name] = entry
    if not legacy:
        raise ValueError("Legacy registry is empty")
    evidence = json.loads((Path(__file__).resolve().parent / "builtin_evidence.json").read_text(encoding="utf-8"))
    outputs = {}
    exceptions = []
    inventory = []
    for name, entry in sorted(legacy.items()):
        if not isinstance(name, str) or not NAME.fullmatch(name) or not isinstance(entry, dict):
            raise ValueError("Invalid registry entry")
        repo, chart = entry.get("repo"), entry.get("chart")
        namespace, version = entry.get("namespace"), entry.get("version")
        if not all(isinstance(v, str) and v for v in (repo, chart, namespace, version)):
            exceptions.append({"id": name, "status": "unlinked", "reason": "missing explicit source, version or namespace"})
            continue
        needs = entry.get("needs", []) or []
        if not isinstance(needs, list) or not all(isinstance(n, str) and "/" in n for n in needs):
            raise ValueError("Invalid dependency list for " + name)
        reasons = []
        if entry.get("installed") is False:
            reasons.append("disabled in legacy registry")
        if repo == "charts" and not (root / "charts" / chart / "Chart.yaml").is_file():
            reasons.append("local chart is absent")
        if name in REPLACEMENTS:
            reasons.append("replacement requires an explicit data and credential cutover")
        manifest = {
            "apiVersion": "selfhost.io/v1alpha1", "kind": "Application",
            "metadata": {"name": name, "version": version, "legacyOrigin": name},
            "spec": {"level": "Basic", "source": {"type": "legacy", "reference": repo + "/" + chart},
                     "deployment": {"namespace": namespace},
                     "migration": {"status": "legacy-authoritative", "legacyNeeds": needs,
                                   "legacyValueFiles": entry.get("valueFiles", []) or [],
                                   "retainedData": True, "exceptions": reasons}}
        }
        if name in REPLACEMENTS:
            manifest["spec"]["migration"]["replacement"] = REPLACEMENTS[name]
        target = root / "catalog" / name / "selfhost.yaml"
        if target.exists():
            existing = yaml.safe_load(target.read_text(encoding="utf-8-sig"))
            if not isinstance(existing, dict) or existing.get("metadata", {}).get("legacyOrigin") != name:
                raise ValueError("Existing metadata is not linked to the expected legacy release")
            if args.refresh_links or existing.get("spec", {}).get("source", {}).get("type") == "legacy":
                if existing["metadata"].get("name") != name or existing.get("spec", {}).get("source", {}).get("type") != "legacy":
                    raise ValueError("Only linked legacy descriptors may be refreshed: " + name)
                existing["metadata"]["version"] = version
                spec = existing["spec"]
                spec["source"] = manifest["spec"]["source"]
                spec.setdefault("deployment", {})["namespace"] = namespace
                spec["migration"] = manifest["spec"]["migration"]
                manifest = existing
            for key in ("settings", "bindings"):
                if key in existing.get("spec", {}):
                    manifest["spec"][key] = existing["spec"][key]
        # Evidence describes upstream products, not proof of the pinned image edition.
        if name not in evidence:
            raise ValueError("Missing license evidence for " + name)
        manifest["metadata"].update(evidence[name])
        spec = manifest["spec"]
        gateway = {"nextcloud", "n8n", "hoppscotch", "backstage", "dependency-track", "plane", "flipt-dev", "flipt-staging", "flipt-prod", "defectdojo", "sonarqube", "notesnook"}
        if name in gateway:
            spec.setdefault("authentication", {"requiredGateway": "authentik", "nativeSSO": "unreviewed", "reviewReason": "Browser middleware does not establish native or machine-client authentication."})
        else:
            spec.setdefault("authentication", {"nativeSSO": "unreviewed", "reviewReason": "Owner must review application and machine-client authentication."})
        # Dependency names identify possible backup sources, not a complete restore plan.
        persistent = {"db/postgres": "postgres", "db/mysql": "mysql", "db/mongodb": "mongodb", "db/clickhouse": "clickhouse", "db/minio": "objects"}
        candidates = sorted({persistent[dep] for dep in needs if dep in persistent})
        spec.setdefault("backup", {"assets": [], "status": "unreviewed", "candidateDependencies": candidates, "reviewReason": "Owner must identify persistent state and verify restore procedures."})
        # Record public service DNS names only. Do not copy connection strings,
        # chart literals or credential-bearing values to the migration log.
        paths = [root / "releases" / v for v in (entry.get("valueFiles") or [name + ".yaml.gotmpl"])]
        if repo == "charts":
            paths.append(root / "charts" / chart / "values.yaml")
        endpoints = set()
        for path in paths:
            if not path.resolve().is_relative_to(root) or not path.is_file():
                continue
            content = path.read_text(encoding="utf-8-sig")
            # Commented examples are not live service references.
            content = "\n".join(line for line in content.splitlines() if not line.lstrip().startswith("#"))
            endpoints.update(re.findall(r"(?<![a-z0-9.-])([a-z0-9-]+[.][a-z0-9-]+[.]svc[.]cluster[.]local)", content))
        bindings = {"postgresql": "postgres", "valkey-primary": "valkey", "valkey-master": "valkey", "valkey-headless": "valkey"}
        referenced = {"db/" + bindings.get(host.split(".")[0], host.split(".")[0]) for host in endpoints if ".db.svc." in host}
        reference_notes = {}
        if name == "glance":
            reference_notes = {ref: "Dashboard description only; not a runtime dependency" for ref in referenced}
        elif name == "monitoring" and "db/minio" in referenced:
            reference_notes["db/minio"] = "Optional metrics scrape target; not a startup dependency"
        review = referenced.difference(needs).difference(reference_notes)
        settings_status = "owner-review-required"
        settings_reason = "No verified resource binding for this release"
        if repo == "bitnami" and (name, chart) in {("postgres", "postgresql"), ("mysql", "mysql"), ("valkey", "valkey"), ("mongodb", "mongodb"), ("clickhouse", "clickhouse"), ("rabbitmq", "rabbitmq"), ("minio", "minio")}:
            settings_status = "vendor-primary-resources"
            settings_reason = "CPU and memory apply to the selected server workload only; auxiliary workloads are excluded"
        elif (name, repo, chart, version.lstrip("v")) in {("traefik", "traefik", "traefik", "41.6.1"), ("cert-manager", "jetstack", "cert-manager", "1.19.1"), ("gitlab", "gitlab", "gitlab", "8.8.2"), ("authentik", "authentik", "authentik", "2024.12.3"), ("harbor", "harbor", "harbor", "1.16.2")}:
            settings_status = "vendor-scoped-resources"
            settings_reason = "Only reviewed containers are configurable; sidecars and other chart workloads are excluded"
        elif (name, repo, chart, version) == ("plane", "charts", "terra-app", "0.1.0"):
            settings_status = "native-release-workloads"
            settings_reason = "Controls the seven Plane release-defined workloads; beat replicas remain fixed at one"
        elif repo == "charts" and (root / "charts" / chart / "values.yaml").is_file():
            chart_values = yaml.safe_load((root / "charts" / chart / "values.yaml").read_text(encoding="utf-8-sig")) or {}
            workloads = (chart_values.get("chart-base") or {}).get("workloads") or []
            if workloads and all(isinstance(w, dict) and w.get("containers") for w in workloads):
                settings_status = "native-chart-base"
                settings_reason = "Controls target declared chart-base workloads and containers; review release-level overrides"
        inventory.append({"legacyID": name, "package": name, "instance": namespace + "/" + name,
                          "version": version, "needs": needs, "endpoints": sorted(endpoints),
                          "reviewReferences": sorted(review), "referenceNotes": reference_notes,
                          "license": manifest["metadata"].get("license", "unknown"),
                          "authentication": spec.get("authentication", {}).get("nativeSSO", "unclassified"),
                          "backup": spec.get("backup", {}).get("assets", []),
                          "backupStatus": spec.get("backup", {}).get("status", "declared"),
                          "settingsStatus": settings_status, "settingsReason": settings_reason,
                          "explicitBindings": sorted(spec.get("bindings", {})),
                          "status": "legacy-authoritative", "replacement": REPLACEMENTS.get(name),
                          "preserveData": True})
        outputs[target] = json.dumps(manifest, indent=2, ensure_ascii=False) + "\n"
        if reasons:
            exceptions.append({"id": name, "status": "legacy-authoritative", "reasons": reasons})
    status = {"schemaVersion": 1, "registryEntries": len(legacy), "linked": len(outputs), "instances": inventory, "exceptions": exceptions}
    outputs[root / "catalog" / "legacy-migration-status.json"] = json.dumps(status, indent=2, ensure_ascii=False) + "\n"
    for file, data in outputs.items():
        if not args.refresh_links and file.exists() and file.read_text(encoding="utf-8-sig") != data:
            raise ValueError("Refusing to overwrite existing catalog metadata: " + str(file))
    if args.write:
        for file, data in outputs.items():
            file.parent.mkdir(parents=True, exist_ok=True)
            if file.exists() and args.refresh_links:
                if file.read_text(encoding="utf-8-sig") != data:
                    import tempfile
                    with tempfile.NamedTemporaryFile(mode="w", dir=file.parent, encoding="utf-8", delete=False) as out:
                        out.write(data)
                    os.replace(out.name, file)
            elif not file.exists():
                fd = os.open(file, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o644)
                with os.fdopen(fd, "w", encoding="utf-8", newline="\n") as out:
                    out.write(data)
    print(json.dumps({"entries": len(legacy), "linked": len(outputs) - 1, "exceptions": len(exceptions), "written": args.write}))


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, TypeError, yaml.YAMLError) as error:
        print("Catalog migration stopped: " + str(error), file=sys.stderr)
        sys.exit(1)
