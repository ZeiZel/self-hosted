#!/usr/bin/env python3
"""Reject simultaneous HPA and KEDA management of the same workload."""
import argparse
import json
import subprocess
import sys


def kubectl(*args):
    p = subprocess.run(["kubectl", *args], stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
    if p.returncode:
        raise RuntimeError("Could not read cluster scaling controllers")
    return p.stdout


def target(item):
    spec = item.get("spec", {})
    ref = spec.get("scaleTargetRef") or {}
    return (item.get("metadata", {}).get("namespace", "default"), ref.get("apiVersion", "apps/v1"), ref.get("kind", "Deployment"), ref.get("name"))


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--candidates", default="")
    args = parser.parse_args()
    resources = kubectl("api-resources", "-o", "name").splitlines()
    hpas = json.loads(kubectl("get", "horizontalpodautoscalers.autoscaling", "-A", "-o", "json"))["items"]
    scaled = []
    if "scaledobjects.keda.sh" in resources:
        scaled = json.loads(kubectl("get", "scaledobjects.keda.sh", "-A", "-o", "json"))["items"]
    if args.candidates:
        with open(args.candidates, encoding="utf-8-sig") as f:
            data = json.load(f)
        candidates = data.get("items", []) if isinstance(data, dict) and data.get("kind") == "List" else [data]
        for item in candidates:
            if item.get("kind") == "ScaledObject":
                scaled = [old for old in scaled if (old.get("metadata", {}).get("namespace"), old.get("metadata", {}).get("name")) != (item.get("metadata", {}).get("namespace"), item.get("metadata", {}).get("name"))]
                scaled.append(item)
            elif item.get("kind") == "HorizontalPodAutoscaler":
                hpas = [old for old in hpas if (old.get("metadata", {}).get("namespace"), old.get("metadata", {}).get("name")) != (item.get("metadata", {}).get("namespace"), item.get("metadata", {}).get("name"))]
                hpas.append(item)
            else:
                raise ValueError("Candidate must be an HPA, ScaledObject or List")
    seen = {}
    for item in scaled:
        key = target(item)
        if not key[-1]:
            raise ValueError("ScaledObject is missing its scale target")
        name = item["metadata"]["name"]
        if key in seen:
            raise ValueError("ScaledObjects %s and %s both manage %s/%s" % (seen[key], name, key[0], key[-1]))
        seen[key] = name
    for hpa in hpas:
        key = target(hpa)
        if key not in seen:
            continue
        owner = seen[key]
        owned = any(ref.get("kind") == "ScaledObject" and ref.get("name") == owner and ref.get("controller") is True for ref in hpa.get("metadata", {}).get("ownerReferences", []))
        if not owned:
            raise ValueError("HPA %s and ScaledObject %s both manage %s/%s" % (hpa["metadata"]["name"], owner, key[0], key[-1]))
    print("No competing scaling controllers found")


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, KeyError, TypeError, RuntimeError) as error:
        print("Scaling check stopped: " + str(error), file=sys.stderr)
        sys.exit(1)
