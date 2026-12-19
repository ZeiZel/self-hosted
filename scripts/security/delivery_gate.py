#!/usr/bin/env python3
"""Run the security delivery gate without displaying secret-bearing tool output."""
import argparse
import importlib.util
import json
import re
import subprocess
import sys
from pathlib import Path
from urllib.parse import urlsplit

IMAGE = re.compile(r"^[A-Za-z0-9][A-Za-z0-9._:/-]*@sha256:[a-f0-9]{64}$")


def run(args):
    try:
        return subprocess.run(args, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL).returncode == 0
    except OSError:
        return False


def main():
    p = argparse.ArgumentParser()
    p.add_argument("--manifest", required=True, help="Rendered Kubernetes JSON document or List")
    p.add_argument("--source", required=True, help="Repository root for secret scanning")
    p.add_argument("--identity", required=True, help="Exact trusted signing identity")
    p.add_argument("--issuer", required=True, help="Exact trusted OIDC issuer")
    args = p.parse_args()
    issuer = urlsplit(args.issuer)
    if issuer.scheme != "https" or not issuer.hostname or issuer.username or issuer.password or issuer.query or issuer.fragment:
        raise ValueError("An HTTPS signing issuer without credentials is required")
    if not args.identity.startswith("https://"):
        raise ValueError("An exact HTTPS signing identity is required")
    module_file = Path(__file__).with_name("audit.py")
    spec = importlib.util.spec_from_file_location("selfhost_security_audit", module_file)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    with open(args.manifest, encoding="utf-8-sig") as f:
        document = json.load(f)
    objects = list(module.objects(document))
    findings = [finding for item in objects for finding in module.audit(item)]
    checks = []
    for rule, argv in (
        ("SH-SECRET-SCAN", ["gitleaks", "detect", "--source", args.source, "--no-git", "--no-banner", "--redact"]),
        ("SH-IMAGE-CONFIG", ["trivy", "config", "--exit-code", "1", "--severity", "HIGH,CRITICAL", args.manifest]),
        ("SH-SCHEMA", ["kubeconform", "-strict", "-summary", args.manifest]),
    ):
        checks.append({"rule": rule, "passed": run(argv)})
    images = set()
    for item in objects:
        pod = module.pod_spec(item)
        if pod is None:
            continue
        for key in ("containers", "initContainers", "ephemeralContainers"):
            for container in pod.get(key, []):
                images.add(container.get("image", ""))
    for image in sorted(images):
        valid = bool(IMAGE.fullmatch(image))
        verified = valid and run(["cosign", "verify", "--certificate-identity", args.identity,
                                  "--certificate-oidc-issuer", args.issuer, image])
        checks.append({"rule": "SH-SIGNATURE", "image": image if valid else "invalid image reference", "passed": verified})
    result = {"findings": findings, "checks": checks}
    print(json.dumps(result, indent=2))
    return 1 if findings or any(not item["passed"] for item in checks) else 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (OSError, ValueError, TypeError, KeyError) as error:
        print("Delivery gate stopped: " + str(error), file=sys.stderr)
        sys.exit(2)
