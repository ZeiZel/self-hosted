#!/usr/bin/env python3
"""Audit Kubernetes JSON manifests for the non-exempt platform baseline."""
import argparse
import json
import sys

CONTROLLERS = {"Deployment", "StatefulSet", "DaemonSet", "ReplicaSet", "Job"}


def pod_spec(obj):
    kind = obj.get("kind")
    spec = obj.get("spec", {})
    if kind == "Pod":
        return spec
    if kind in CONTROLLERS:
        return spec.get("template", {}).get("spec", {})
    if kind == "CronJob":
        return spec.get("jobTemplate", {}).get("spec", {}).get("template", {}).get("spec", {})
    return None


def objects(obj):
    if isinstance(obj, list):
        for item in obj:
            yield from objects(item)
    elif isinstance(obj, dict):
        if obj.get("kind") == "List":
            yield from objects(obj.get("items", []))
        else:
            yield obj


def audit(obj):
    spec = pod_spec(obj)
    if spec is None:
        return []
    meta = obj.get("metadata", {})
    resource = "/".join((obj.get("kind", "unknown"), meta.get("namespace", "default"), meta.get("name", "unknown")))
    findings = []
    def add(rule, container, remedy):
        findings.append({"resource": resource, "container": container, "rule": rule,
                         "remedy": remedy, "impact": "Admission enforcement rejects this workload"})
    pod_security = spec.get("securityContext") or {}
    for key in ("initContainers", "containers", "ephemeralContainers"):
        for container in spec.get(key, []):
            name = container.get("name", "unknown")
            image = container.get("image", "")
            last = image.rsplit("/", 1)[-1]
            if not image or ("@sha256:" not in image and (":" not in last or last.rsplit(":", 1)[-1].lower() == "latest")):
                add("SH-IMAGE-TAG", name, "Pin the image to a non-latest tag or digest")
            security = container.get("securityContext") or {}
            user = security.get("runAsUser", pod_security.get("runAsUser"))
            nonroot = security.get("runAsNonRoot", pod_security.get("runAsNonRoot"))
            if user == 0 or nonroot is not True:
                add("SH-NONROOT", name, "Set runAsNonRoot and use a non-root UID")
            if security.get("privileged") is True:
                add("SH-PRIVILEGED", name, "Remove privileged mode")
            if security.get("allowPrivilegeEscalation") is not False:
                add("SH-ESCALATION", name, "Set allowPrivilegeEscalation to false")
            if security.get("readOnlyRootFilesystem") is not True:
                add("SH-READONLY", name, "Set readOnlyRootFilesystem to true")
            limits = (container.get("resources") or {}).get("limits") or {}
            if not limits.get("cpu") or not limits.get("memory"):
                add("SH-LIMITS", name, "Set CPU and memory limits")
    return findings


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("manifest", help="Kubernetes JSON or JSON List")
    parser.add_argument("--enforce", action="store_true", help="Return nonzero when violations exist")
    args = parser.parse_args()
    with open(args.manifest, encoding="utf-8-sig") as source:
        document = json.load(source)
    findings = [finding for obj in objects(document) for finding in audit(obj)]
    print(json.dumps({"findings": findings, "count": len(findings)}, indent=2))
    return 1 if args.enforce and findings else 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (OSError, ValueError) as error:
        print("Audit failed: " + str(error), file=sys.stderr)
        sys.exit(2)
