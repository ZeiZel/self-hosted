#!/usr/bin/env python3
"""Fail closed if rendered SeaweedFS does not consume injected S3 identities."""
import os
import re
import subprocess
import sys
import yaml

PINNED = re.compile(r"^.+(?::(?!latest$)[^/:]+|@sha256:[a-f0-9]{64})$")


def pod_template(obj):
    kind = obj.get("kind")
    spec = obj.get("spec", {})
    if kind in ("Deployment", "DaemonSet", "StatefulSet", "Job"):
        return spec.get("template", {})
    if kind == "CronJob":
        return spec.get("jobTemplate", {}).get("spec", {}).get("template", {})
    return None


def main():
    helmfile = os.environ["SELFHOST_S3_HELMFILE"]
    result = subprocess.run(["helmfile", "--file", helmfile, "template"], stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
    if result.returncode:
        raise ValueError("Could not render the pinned SeaweedFS state")
    try:
        objects = [item for item in yaml.safe_load_all(result.stdout) if isinstance(item, dict)]
    except yaml.YAMLError:
        raise ValueError("SeaweedFS state did not render valid manifests") from None
    gateways = 0
    for obj in objects:
        if obj.get("kind") == "Secret":
            raise ValueError("SeaweedFS state must not create Kubernetes Secrets")
        template = pod_template(obj)
        if template is None:
            continue
        spec = template.get("spec", {})
        pod_security = spec.get("securityContext") or {}
        if pod_security.get("runAsNonRoot") is not True or pod_security.get("runAsUser") == 0:
            raise ValueError("SeaweedFS workloads require non-root pod security")
        if any("hostPath" in volume for volume in spec.get("volumes", [])):
            raise ValueError("SeaweedFS workloads must not use hostPath volumes")
        for container in spec.get("containers", []) + spec.get("initContainers", []):
            image = container.get("image", "")
            security = container.get("securityContext") or {}
            resources = container.get("resources") or {}
            if not PINNED.fullmatch(image) or image.rsplit(":", 1)[-1].lower() == "latest" or security.get("runAsUser") == 0 or security.get("privileged") is True:
                raise ValueError("SeaweedFS workload image or container security is invalid")
            if security.get("allowPrivilegeEscalation") is not False or security.get("readOnlyRootFilesystem") is not True:
                raise ValueError("SeaweedFS containers require restricted security settings")
            if not all((resources.get(kind) or {}).get(metric) for kind in ("requests", "limits") for metric in ("cpu", "memory")):
                raise ValueError("SeaweedFS containers require CPU and memory requests and limits")
        labels = template.get("metadata", {}).get("labels", {})
        if labels.get("app.kubernetes.io/component") == "s3":
            gateways += 1
            annotations = template.get("metadata", {}).get("annotations", {})
            if spec.get("serviceAccountName") != os.environ["SELFHOST_S3_SERVICE_ACCOUNT"] or spec.get("automountServiceAccountToken") is False:
                raise ValueError("SeaweedFS gateway is not using the reviewed service account")
            if str(annotations.get("vault.hashicorp.com/agent-inject", "")).lower() != "true":
                raise ValueError("SeaweedFS gateway has no Vault injection")
            if annotations.get("vault.hashicorp.com/role") != os.environ["SELFHOST_S3_VAULT_ROLE"] or annotations.get("vault.hashicorp.com/agent-inject-secret-s3.json") != os.environ["SELFHOST_S3_VAULT_PATH"]:
                raise ValueError("SeaweedFS gateway identity does not match the reviewed provider")
            commands = " ".join(str(part) for c in spec.get("containers", []) for part in c.get("command", []) + c.get("args", []))
            if commands.count("-config=/vault/secrets/s3.json") != 1 or commands.count("-config=") != 1:
                raise ValueError("SeaweedFS gateway is not bound to the injected identity configuration")
    if gateways != 1:
        raise ValueError("Expected one separately authenticated SeaweedFS gateway")
    print("SeaweedFS gateway requires scoped Vault identities")


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, KeyError, TypeError) as error:
        print("SeaweedFS provisioning stopped: " + str(error), file=sys.stderr)
        sys.exit(1)
