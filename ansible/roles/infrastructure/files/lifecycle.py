#!/usr/bin/env python3
"""Bind a single Ansible operation to its Git revision and observed resource UIDs."""
import fcntl
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import yaml


def run(*args, stdin=None):
    cmd = subprocess.run(args, input=stdin, text=True, capture_output=True, timeout=1800)
    if cmd.returncode:
        raise RuntimeError(f"{args[0]} operation failed. Inspect controller logs before resuming.")
    return cmd.stdout.strip()


def main(operation, action, context, identity, revision, backup, destination, approval):
    if not re.fullmatch(r"[a-z0-9][a-z0-9-]{0,62}", operation):
        raise ValueError("Invalid operation ID")
    cluster, environment, namespace, release = identity.split("/")
    if not all(re.fullmatch(r"[a-z0-9][a-z0-9-]*", v) for v in identity.split("/")):
        raise ValueError("Invalid scope")
    if run("git", "rev-parse", "HEAD") != revision or run("git", "status", "--porcelain", "--", ".", "../ansible"):
        raise ValueError("Commit or restore pending deployment changes before execution")
    if run("kubectl", "config", "current-context") != context:
        raise ValueError("Unexpected cluster context")
    state = yaml.safe_load((Path("envs") / environment / "selfhost-instances.yaml").read_text())
    matches = [i for i in state["instances"] if (i["cluster"], i["environment"], i["namespace"], i["release"]) ==
               (cluster, environment, namespace, release)]
    if len(matches) != 1:
        raise ValueError("Ambiguous instance")
    item = matches[0]
    deleting = action in {"uninstall", "purge"}
    if deleting and item["enabled"]:
        raise ValueError("Disable the release before removal")
    selector = "app.kubernetes.io/instance=" + release
    identity_hash = hashlib.sha256(identity.encode()).hexdigest()
    directory = Path(".selfhost-generated") / "operations"
    directory.mkdir(mode=0o700, parents=True, exist_ok=True)
    lock = os.open(directory / identity_hash, os.O_CREAT | os.O_RDWR | os.O_NOFOLLOW, 0o600)
    fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
    def get(resource, *options):
        return json.loads(run("kubectl", "--context", context, "-n", namespace, "get", resource, *options, "-o", "json"))
    objects = get("deployments,statefulsets,daemonsets,pvc,jobs", "-l", selector)["items"]
    affected, volumes, hooks, workloads = [], [], [], []
    for obj in objects:
        meta, kind = obj["metadata"], obj["kind"]
        annotations = meta.get("annotations", {})
        owned = annotations.get("meta.helm.sh/release-name") == release and annotations.get("meta.helm.sh/release-namespace") == namespace
        ref = {"name": meta["name"], "kind": kind, "uid": meta["uid"], "owned": owned}
        affected.append(ref)
        if kind == "PersistentVolumeClaim":
            volumes.append(ref)
            if action == "uninstall" and owned and annotations.get("helm.sh/resource-policy") != "keep":
                raise ValueError("A PVC lacks Helm retention. Mark it keep and redeploy before uninstalling.")
        elif kind == "Job":
            if annotations.get("helm.sh/hook"):
                hooks.append(meta["name"])
        elif owned:
            workloads.append(ref)
    if action == "restart" and not workloads:
        raise ValueError("No matching owned workloads")
    if action == "purge" and (workloads or not volumes or any(not v["owned"] for v in volumes)):
        raise ValueError("Purge requires detached PVCs with exact Helm ownership")
    if action == "purge":
        attached = {v["persistentVolumeClaim"]["claimName"] for pod in get("pods")["items"]
                    for v in pod["spec"].get("volumes", []) if "persistentVolumeClaim" in v}
        if any(v["name"] in attached for v in volumes):
            raise ValueError("A selected PVC is still mounted")
    if action == "restore":
        if not re.fullmatch(r"recovery-[a-z0-9-]+", destination) or destination == namespace:
            raise ValueError("Use a new recovery namespace")
        if run("kubectl", "get", "namespace", destination, "--ignore-not-found", "-o", "name"):
            raise ValueError("The recovery namespace is already in use")
    if action == "backup":
        backup = backup or release[:32] + "-" + revision[:10] + "-" + hashlib.sha256((identity + operation).encode()).hexdigest()[:10]
    if deleting or action == "restore":
        if not re.fullmatch(r"[a-z0-9][a-z0-9.-]*", backup):
            raise ValueError("Select a completed backup")
        saved = json.loads(run("kubectl", "-n", "velero", "get", "backup.velero.io", backup, "-o", "json"))
        spec = saved["spec"]
        if (saved["status"]["phase"] != "Completed" or spec.get("includedNamespaces") != [namespace] or
                spec.get("labelSelector", {}).get("matchLabels", {}).get("app.kubernetes.io/instance") != release):
            raise ValueError("Backup scope or status mismatch")
        if action == "purge" and saved["metadata"].get("annotations", {}).get("selfhost.io/restore-tested") != identity_hash:
            raise ValueError("Purge requires a recorded successful isolated restore of this exact instance")
    registry = {}
    for path in sorted(Path("apps").glob("*.yaml")):
        registry.update((yaml.safe_load(path.read_text(encoding="utf-8-sig")) or {}).get("apps") or {})
    key = namespace + "/" + release
    consumers = [i["release"] for i in state["instances"] if i["cluster"] == cluster and i["enabled"] and
                 key in (registry.get(i["packageRef"], {}).get("needs") or [])]
    if consumers and deleting:
        raise ValueError("Detach dependent releases before removal")
    report = {"operation": operation, "identity": identity, "action": action, "revision": revision, "context": context,
              "backup": backup, "destination": destination, "instanceHash": identity_hash,
              "affected": sorted(affected, key=lambda x: (x["kind"], x["name"])), "consumers": sorted(consumers),
              "hooks": sorted(hooks), "dependenciesRetained": registry.get(item["packageRef"], {}).get("needs", []),
              "retainsPVCs": action != "purge", "manualCutover": action == "restore"}
    digest = hashlib.sha256(json.dumps(report, sort_keys=True).encode()).hexdigest()
    if not approval:
        print(json.dumps({**report, "digest": digest}))
        return
    if approval != digest:
        raise ValueError("Scope changed since preview")
    receipt = directory / (identity_hash + "-" + operation + ".receipt")
    try:
        with receipt.open("x") as stream:
            stream.write("started " + digest)
    except FileExistsError:
        raise ValueError("Operation was previously started. Reconcile its outcome before retrying.") from None
    if action == "backup":
        run("velero", "backup", "create", backup, "--include-namespaces", namespace, "--selector", selector,
            "--exclude-resources", "secrets", "--default-volumes-to-fs-backup", "--wait")
    elif action == "restore":
        run("kubectl", "create", "namespace", destination)
        policy = {"apiVersion": "networking.k8s.io/v1", "kind": "NetworkPolicy", "metadata": {
            "name": "isolate", "namespace": destination}, "spec": {"podSelector": {}, "policyTypes": ["Ingress", "Egress"]}}
        run("kubectl", "create", "-f", "-", stdin=json.dumps(policy))
        run("velero", "restore", "create", "--from-backup", backup, "--namespace-mappings", namespace + ":" + destination,
            "--include-resources", "persistentvolumeclaims,persistentvolumes", "--wait")
    elif action == "restart":
        for resource in workloads:
            ref = resource["kind"].lower() + "/" + resource["name"]
            if get(ref)["metadata"]["uid"] != resource["uid"]:
                raise ValueError("The reviewed workload has been replaced")
            run("kubectl", "--context", context, "-n", namespace, "rollout", "restart", ref)
            run("kubectl", "-n", namespace, "rollout", "status", ref, "--timeout=5m")
    elif action == "uninstall":
        if release not in registry or registry[release]["namespace"] != namespace:
            raise ValueError("Cannot safely map this release to Helmfile")
        run("helmfile", "-e", environment, "--selector", "name=" + release + ",namespace=" + namespace, "destroy")
    elif action == "purge":
        for volume in volumes:
            if get("pvc", volume["name"])["metadata"]["uid"] != volume["uid"]:
                raise ValueError("Volume was replaced")
            from kubernetes import client, config
            config.load_kube_config(context=context)
            api = client.CoreV1Api()
            api.delete_namespaced_persistent_volume_claim(
                volume["name"], namespace,
                body=client.V1DeleteOptions(preconditions=client.V1Preconditions(uid=volume["uid"])))
    else:
        raise ValueError("Unsupported action")
    receipt.write_text("completed")
    print(json.dumps({**report, "completed": True, "digest": digest}))


if __name__ == "__main__":
    try:
        main(*sys.argv[1:])
    except Exception as error:
        raise SystemExit(str(error) if isinstance(error, (RuntimeError, ValueError)) else "Lifecycle operation stopped") from None
