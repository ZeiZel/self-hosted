#!/usr/bin/env python3
"""Read only workload status and export a minimal observation for the API."""
import datetime
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile


def collect(context, namespace, resource):
    command = ["kubectl", "--context", context, "--namespace", namespace, "get", resource, "-o", "json"]
    output = subprocess.run(command, timeout=40, capture_output=True, check=True)
    return json.loads(output.stdout)["items"]


def main(context, cluster, environment, namespace, directory):
    reports = {}
    for item in collect(context, namespace, "deployments,statefulsets,daemonsets"):
        meta = item["metadata"]
        labels = meta.get("labels", {})
        name = meta["name"]
        release = meta.get("annotations", {}).get("meta.helm.sh/release-name")
        if not release or labels.get("app.kubernetes.io/instance", release) != release:
            continue
        status = item.get("status", {})
        key = (item["kind"], name)
        reports[key] = {
            "release": release, "kind": key[0], "name": name, "uid": meta["uid"],
            "ready": status.get("readyReplicas", status.get("numberReady", 0)),
            "desired": item["spec"].get("replicas", status.get("desiredNumberScheduled")),
            "generation": meta.get("generation"), "observedGeneration": status.get("observedGeneration"),
            "nodePool": item["spec"]["template"]["spec"].get("nodeSelector", {}).get("selfhost.io/pool"),
        }
    try:
        autoscalers = collect(context, namespace, "verticalpodautoscalers.autoscaling.k8s.io")
    except (subprocess.CalledProcessError, subprocess.TimeoutExpired):
        autoscalers = []
    for item in autoscalers:
        spec = item["spec"]
        ref = spec.get("targetRef", {})
        key = (ref.get("kind"), ref.get("name"))
        if key not in reports or spec.get("updatePolicy", {}).get("updateMode") != "Off":
            continue
        target = item.get("status", {}).get("recommendation", {}).get("containerRecommendations", [])
        reports[key]["recommendations"] = [
            {"container": row["containerName"], "cpu": row["target"].get("cpu"),
             "memory": row["target"].get("memory")} for row in target if row.get("target")]
        reports[key]["recommender"] = "VPA (Off)"
        if item["metadata"].get("labels", {}).get("creator") == "goldilocks":
            reports[key]["recommender"] = "Goldilocks / VPA (Off)"
    result = {"observedAt": datetime.datetime.now(datetime.timezone.utc).isoformat(),
              "environment": environment, "cluster": cluster, "namespace": namespace,
              "items": list(reports.values())}
    path = Path(directory) / f"{cluster}.{environment}.{namespace}.json"
    fd, tmp = tempfile.mkstemp(dir=path.parent)
    try:
        with os.fdopen(fd, "w") as stream:
            json.dump(result, stream)
            stream.flush()
            os.fsync(stream.fileno())
        os.replace(tmp, path)
    finally:
        Path(tmp).unlink(missing_ok=True)


if __name__ == "__main__":
    main(*sys.argv[1:])
