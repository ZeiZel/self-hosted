#!/usr/bin/env python3
"""Fail closed before applying a reviewed Redis topology state."""
import os
import re
import subprocess
import sys

import yaml


def fail(message):
    raise ValueError(message)


def main():
    result = subprocess.run(
        ["helmfile", "--file", os.environ["SELFHOST_REDIS_HELMFILE"], "template"],
        stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True, check=False,
    )
    if result.returncode:
        fail("Redis topology rendering failed")
    objects = [obj for obj in yaml.safe_load_all(result.stdout) if isinstance(obj, dict)]
    topology = os.environ["SELFHOST_REDIS_TOPOLOGY"]
    release = os.environ["SELFHOST_REDIS_RELEASE"]
    image = os.environ["SELFHOST_REDIS_IMAGE"]
    path = os.environ["SELFHOST_REDIS_ACL_PATH"]
    role = os.environ["SELFHOST_REDIS_VAULT_ROLE"]
    tls = os.environ["SELFHOST_REDIS_TLS_SECRET"]
    stateful = []
    policies = []
    configuration = []
    for obj in objects:
        kind = obj.get("kind")
        if kind == "Secret":
            fail("Rendered Redis topology must not create Secrets")
        if kind == "ConfigMap":
            configuration.extend(str(v) for v in obj.get("data", {}).values())
        if kind == "NetworkPolicy":
            policies.append(obj)
        if kind == "Service":
            for port in obj.get("spec", {}).get("ports", []):
                if port.get("port") in (6379, 26379) and "tls" not in str(port.get("name", "")).lower():
                    fail("Redis and Sentinel service ports must identify TLS")
        if kind == "StatefulSet":
            stateful.append(obj)
    if not stateful or not policies or not any(set(p.get("spec", {}).get("policyTypes", [])) >= {"Ingress", "Egress"} for p in policies):
        fail("Redis topology requires a StatefulSet and NetworkPolicy")
    if max(int(s.get("spec", {}).get("replicas", 1)) for s in stateful) < (3 if topology == "cluster" else 2):
        fail("Redis topology requires multiple replicas")
    config = "\n".join(configuration).lower()
    for directive in ("port 0", "tls-port", "tls-cert-file", "tls-key-file", "tls-ca-cert-file", "tls-replication yes", "aclfile /vault/secrets/users.acl"):
        if directive not in config:
            fail("Redis topology lacks required TLS or ACL configuration")
    if topology == "cluster" and "tls-cluster yes" not in config:
        fail("Redis Cluster bus must use TLS")
    if topology == "sentinel" and ("sentinel monitor" not in config or "sentinel auth-user" not in config or "sentinel auth-pass" not in config):
        fail("Sentinel monitoring must use authenticated Redis connections")
    for line in config.splitlines():
        if re.search(r"\b(auth-pass|masterauth|requirepass)\b", line) and not re.search(r"\$\{[a-z_][a-z0-9_]*\}", line):
            fail("Redis configuration must not contain literal passwords")
    for sts in stateful:
        template = sts.get("spec", {}).get("template", {})
        annotations = template.get("metadata", {}).get("annotations", {})
        spec = template.get("spec", {})
        if annotations.get("vault.hashicorp.com/agent-inject") != "true" or annotations.get("vault.hashicorp.com/role") != role or annotations.get("vault.hashicorp.com/agent-inject-secret-users.acl") != path:
            fail("Each Redis pod must inject the scoped Vault ACL")
        if ".Data.data.acl" not in annotations.get("vault.hashicorp.com/agent-inject-template-users.acl", "") or annotations.get("vault.hashicorp.com/error-on-missing-key-users.acl") != "true":
            fail("Redis ACL injection must fail on a missing ACL")
        if not spec.get("serviceAccountName") or spec.get("automountServiceAccountToken") is False:
            fail("Each Redis pod requires a Vault-bound service account")
        if not any(v.get("secret", {}).get("secretName") == tls for v in spec.get("volumes", [])):
            fail("Each Redis pod requires the selected TLS certificate")
        startup = " ".join(str(part) for c in spec.get("containers", []) for part in c.get("command", []) + c.get("args", []))
        if "user default off" not in startup or "/vault/secrets/users.acl" not in startup or "grep" not in startup:
            fail("Redis startup must reject an enabled default ACL user")
        for container in spec.get("containers", []):
            if container.get("image") != image:
                fail("Every topology container must use the explicitly pinned Redis 8 image")
            context = container.get("securityContext", {})
            resources = container.get("resources", {})
            if context.get("allowPrivilegeEscalation") is not False or not resources.get("requests") or not resources.get("limits"):
                fail("Redis containers require restricted privileges and resource bounds")
            for env in container.get("env", []):
                if any(term in env.get("name", "").lower() for term in ("password", "secret", "token")) and env.get("value"):
                    fail("Redis credentials must not be embedded in the rendered workload")
    print("Redis topology security requirements are present")


if __name__ == "__main__":
    try:
        main()
    except (ValueError, KeyError, OSError, yaml.YAMLError) as error:
        print("Redis topology preflight failed: " + str(error), file=sys.stderr)
        sys.exit(1)
