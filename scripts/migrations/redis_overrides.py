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
    p.add_argument("--vault-role", required=True)
    p.add_argument("--vault-path", required=True)
    p.add_argument("--vault-namespace", default="identity")
    p.add_argument("--vault-pod-name", default="openbao")
    p.add_argument("--redis-user", required=True)
    p.add_argument("--port", type=int, default=6379)
    p.add_argument("--output", required=True, help="File name under .selfhost-generated")
    a = p.parse_args()
    if not NAME.fullmatch(a.namespace) or not NAME.fullmatch(a.pod_name):
        raise ValueError("Invalid destination namespace or pod label")
    if not NAME.fullmatch(a.vault_role) or not NAME.fullmatch(a.redis_user) or not NAME.fullmatch(a.vault_namespace) or not NAME.fullmatch(a.vault_pod_name) or not re.fullmatch(r"[a-zA-Z0-9_/-]+", a.vault_path) or ".." in a.vault_path:
        raise ValueError("Invalid Vault role, secret path, or Redis user")
    suffix = "." + a.namespace + ".svc.cluster.local"
    if not a.host.endswith(suffix) or not NAME.fullmatch(a.host[:-len(suffix)]):
        raise ValueError("Host must be a Kubernetes service FQDN in the destination namespace")
    if not 1 <= a.port <= 65535 or not re.fullmatch(r"[a-z0-9][a-z0-9-]*\.json", a.output):
        raise ValueError("Invalid destination port or output name")
    values = {"n8n": {"redisTLS": True, "redisHost": a.host}, "chart-base": {"containerEnvOverrides": {"n8n": {
        "QUEUE_BULL_REDIS_HOST": a.host,
        "QUEUE_BULL_REDIS_PORT": str(a.port),
        "QUEUE_BULL_REDIS_TLS": "true",
        "QUEUE_BULL_REDIS_USERNAME": a.redis_user,
        "QUEUE_BULL_REDIS_PASSWORD_FILE": "/vault/secrets/redis_password",
        "NODE_EXTRA_CA_CERTS": "/vault/secrets/redis_ca.pem"}},
        "serviceAccount": {"automount": False},
        "workloadPodAnnotations": {
            "vault.hashicorp.com/agent-inject": "true",
            "vault.hashicorp.com/role": a.vault_role,
            "vault.hashicorp.com/agent-inject-secret-redis_password": a.vault_path,
            "vault.hashicorp.com/agent-inject-template-redis_password": '{{ with secret "' + a.vault_path + '" }}{{ .Data.data.password }}{{ end }}',
            "vault.hashicorp.com/agent-inject-secret-redis_ca.pem": a.vault_path,
            "vault.hashicorp.com/agent-inject-template-redis_ca.pem": '{{ with secret "' + a.vault_path + '" }}{{ .Data.data.ca_cert }}{{ end }}'
        }, "networkPolicy": {"connectionEgress": [{
            "to": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": a.namespace}},
                    "podSelector": {"matchLabels": {"app.kubernetes.io/name": a.pod_name}}}],
            "ports": [{"protocol": "TCP", "port": a.port}]}, {
            "to": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": a.vault_namespace}},
                    "podSelector": {"matchLabels": {"app.kubernetes.io/name": a.vault_pod_name}}}],
            "ports": [{"protocol": "TCP", "port": 8200}]}]}}}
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
