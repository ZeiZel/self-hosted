#!/usr/bin/env python3
"""Generate non-secret per-consumer S3 endpoint migration values."""
import argparse
import hashlib
import json
import os
import re
import sys
from pathlib import Path
from urllib.parse import urlsplit

NAME = re.compile(r"^[a-z0-9](?:[-a-z0-9]*[a-z0-9])?$")
BUCKET = re.compile(r"^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$")


def main():
    p = argparse.ArgumentParser()
    p.add_argument("--kubernetes-path", required=True)
    p.add_argument("--consumer", choices=["affine"], required=True)
    p.add_argument("--endpoint", required=True)
    p.add_argument("--bucket", required=True)
    p.add_argument("--namespace", required=True)
    p.add_argument("--pod-name", required=True, help="Destination app.kubernetes.io/name")
    p.add_argument("--output", required=True)
    a = p.parse_args()
    if not NAME.fullmatch(a.namespace) or not NAME.fullmatch(a.pod_name):
        raise ValueError("Invalid destination namespace or pod label")
    u = urlsplit(a.endpoint)
    suffix = "." + a.namespace + ".svc.cluster.local"
    if u.scheme != "https" or not u.hostname or not u.hostname.endswith(suffix) or not NAME.fullmatch(u.hostname[:-len(suffix)]):
        raise ValueError("Endpoint must be an HTTPS Kubernetes service in the destination namespace")
    if u.username or u.password or u.path not in ("", "/") or u.query or u.fragment:
        raise ValueError("Endpoint must not contain credentials, paths, query parameters or fragments")
    port = u.port or 443
    if not BUCKET.fullmatch(a.bucket) or not re.fullmatch(r"[a-z0-9][a-z0-9-]*\.json", a.output):
        raise ValueError("Invalid bucket or output name")
    values = {"chart-base": {"containerEnvOverrides": {"affine": {
        "AFFINE_S3_ENDPOINT": a.endpoint.rstrip("/"), "AFFINE_S3_BUCKET": a.bucket}},
        "networkPolicy": {"connectionEgress": [{"to": [{
            "namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": a.namespace}},
            "podSelector": {"matchLabels": {"app.kubernetes.io/name": a.pod_name}}}],
            "ports": [{"protocol": "TCP", "port": port}]}]}}}
    data = (json.dumps(values, sort_keys=True, indent=2) + "\n").encode()
    root = Path(a.kubernetes_path).resolve()
    out_dir = root / ".selfhost-generated"
    out_dir.mkdir(mode=0o700, exist_ok=True)
    if out_dir.is_symlink() or not out_dir.resolve().is_relative_to(root):
        raise ValueError("Generated values directory must be inside Kubernetes root")
    fd = os.open(out_dir / a.output, os.O_CREAT | os.O_EXCL | os.O_WRONLY | os.O_NOFOLLOW, 0o600)
    with os.fdopen(fd, "wb") as f:
        f.write(data)
    print(json.dumps({"path": ".selfhost-generated/" + a.output, "checksum": hashlib.sha256(data).hexdigest()}))


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, TypeError) as error:
        print("Migration values rejected: " + str(error), file=sys.stderr)
        sys.exit(1)
