#!/usr/bin/env python3
"""Generate a non-secret, per-consumer Redis migration values file."""
import argparse
import hashlib
import json
import os
import re
import sys
from pathlib import Path

NAME = re.compile(r"^[a-z0-9](?:[-a-z0-9]*[a-z0-9])?$")


def main():
    p = argparse.ArgumentParser()
    p.add_argument("--kubernetes-path", required=True)
    p.add_argument("--consumer", choices=["n8n"], required=True)
    p.add_argument("--host", required=True)
    p.add_argument("--namespace", required=True)
    p.add_argument("--pod-name", required=True, help="Destination app.kubernetes.io/name")
    p.add_argument("--port", type=int, default=6379)
    p.add_argument("--output", required=True, help="File name under .selfhost-generated")
    a = p.parse_args()
    if not NAME.fullmatch(a.namespace) or not NAME.fullmatch(a.pod_name):
        raise ValueError("Invalid destination namespace or pod label")
    suffix = "." + a.namespace + ".svc.cluster.local"
    if not a.host.endswith(suffix) or not NAME.fullmatch(a.host[:-len(suffix)]):
        raise ValueError("Host must be a Kubernetes service FQDN in the destination namespace")
    if not 1 <= a.port <= 65535 or not re.fullmatch(r"[a-z0-9][a-z0-9-]*\.json", a.output):
        raise ValueError("Invalid destination port or output name")
    values = {"chart-base": {"containerEnvOverrides": {"n8n": {
        "QUEUE_BULL_REDIS_HOST": a.host,
        "QUEUE_BULL_REDIS_PORT": str(a.port),
        "QUEUE_BULL_REDIS_TLS": "true"}}, "networkPolicy": {"connectionEgress": [{
            "to": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": a.namespace}},
                    "podSelector": {"matchLabels": {"app.kubernetes.io/name": a.pod_name}}}],
            "ports": [{"protocol": "TCP", "port": a.port}]}]}}}
    data = (json.dumps(values, sort_keys=True, indent=2) + "\n").encode()
    root = Path(a.kubernetes_path).resolve()
    out_dir = root / ".selfhost-generated"
    out_dir.mkdir(mode=0o700, exist_ok=True)
    if out_dir.is_symlink() or not out_dir.resolve().is_relative_to(root):
        raise ValueError("Generated values directory must be inside Kubernetes root")
    target = out_dir / a.output
    fd = os.open(target, os.O_CREAT | os.O_EXCL | os.O_WRONLY | os.O_NOFOLLOW, 0o600)
    with os.fdopen(fd, "wb") as f:
        f.write(data)
    print(json.dumps({"path": ".selfhost-generated/" + a.output, "checksum": hashlib.sha256(data).hexdigest()}))


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, TypeError) as error:
        print("Migration values rejected: " + str(error), file=sys.stderr)
        sys.exit(1)
