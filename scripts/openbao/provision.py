#!/usr/bin/env python3
"""Provision narrowly scoped OpenBao Kubernetes roles from a JSON manifest."""
import argparse
import json
import os
import re
import stat
import subprocess
import sys

NAME = re.compile(r"^[a-z0-9](?:[-a-z0-9]*[a-z0-9])?$")
PATH = re.compile(r"^[a-zA-Z0-9_/-]+$")


def run(*args, stdin=None, allow_empty=False):
    p = subprocess.run(["bao", *args], input=stdin, text=True, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    if p.returncode:
        if allow_empty and "No value found" in (p.stderr + p.stdout):
            return "[]"
        raise RuntimeError("OpenBao operation failed: " + " ".join(args[:2]))
    return p.stdout


def valid(value, pattern, field):
    if not isinstance(value, str) or not pattern.fullmatch(value) or ".." in value:
        raise ValueError("Invalid " + field)
    return value


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("manifest")
    args = parser.parse_args()
    if not os.environ.get("BAO_ADDR", "").startswith("https://") or not os.environ.get("BAO_TOKEN") or not os.environ.get("BAO_CACERT") or os.environ.get("BAO_SKIP_VERIFY", "").lower() in ("1", "true"):
        raise ValueError("Authenticated OpenBao HTTPS with certificate validation is required")
    with open(args.manifest, encoding="utf-8-sig") as source:
        config = json.load(source)
    mount = valid(config.get("mount", "secret"), NAME, "mount")
    auth = valid(config.get("auth", "kubernetes"), NAME, "auth mount")
    workloads = config["workloads"]
    if not isinstance(workloads, list) or not workloads:
        raise ValueError("At least one workload is required")
    entries, seen = [], set()
    for item in workloads:
        role = valid(item["role"], NAME, "role")
        namespace = valid(item["namespace"], NAME, "namespace")
        account = valid(item["serviceAccount"], NAME, "service account")
        paths = item["paths"]
        if role in seen or not isinstance(paths, list) or not paths:
            raise ValueError("Roles must be unique and have at least one path")
        seen.add(role)
        checked = [valid(path, PATH, "secret path").strip("/") for path in paths]
        if any(not path or "//" in path for path in checked):
            raise ValueError("Invalid secret path")
        entries.append((role, namespace, account, checked))
    audit_path = config.get("auditFile", "/openbao/audit/audit.log")
    if not isinstance(audit_path, str) or not os.path.isabs(audit_path) or ".." in audit_path:
        raise ValueError("Audit path must be absolute")
    kube = config["kubernetes"]
    host = kube["host"]
    if not isinstance(host, str) or not host.startswith("https://"):
        raise ValueError("Kubernetes host must use HTTPS")
    ca = os.path.abspath(kube["caFile"])
    reviewer = os.path.abspath(kube["reviewerTokenFile"])
    fd = os.open(reviewer, os.O_RDONLY | os.O_NOFOLLOW)
    info = os.fstat(fd)
    os.close(fd)
    if not stat.S_ISREG(info.st_mode) or info.st_uid != os.geteuid() or info.st_mode & 0o077 or not os.path.isfile(ca):
        raise ValueError("Kubernetes CA and private reviewer token files are required")
    audits = json.loads(run("audit", "list", "-format=json"))
    mounts = json.loads(run("secrets", "list", "-format=json"))
    auths = json.loads(run("auth", "list", "-format=json"))
    policies = set(json.loads(run("policy", "list", "-format=json")))
    if "file/" in audits and (audits["file/"].get("type") != "file" or audits["file/"].get("options", {}).get("file_path") != audit_path):
        raise ValueError("Existing file audit device differs from the requested configuration")
    if mount + "/" in mounts and (mounts[mount + "/"].get("type") != "kv" or mounts[mount + "/"].get("options", {}).get("version") != "2"):
        raise ValueError("Existing secret mount is not KV v2")
    if auth + "/" in auths and auths[auth + "/"].get("type") != "kubernetes":
        raise ValueError("Existing auth mount is not Kubernetes")
    needs_auth_config = auth + "/" not in auths
    if not needs_auth_config:
        raw_config = json.loads(run("read", "-format=json", "auth/" + auth + "/config", allow_empty=True))
        existing = raw_config.get("data", {}) if isinstance(raw_config, dict) else {}
        existing_roles = set(json.loads(run("list", "-format=json", "auth/" + auth + "/role", allow_empty=True)))
        with open(ca, encoding="utf-8") as source:
            ca_text = source.read()
        if not existing.get("kubernetes_host") and not existing_roles:
            needs_auth_config = True
        elif existing.get("kubernetes_host") != host or existing.get("kubernetes_ca_cert", "").strip() != ca_text.strip():
            raise ValueError("Existing Kubernetes auth configuration differs; use a separate mount")
    else:
        existing_roles = set()
    prepared = []
    for role, namespace, account, paths in entries:
        policy = "\n".join('path "' + mount + '/data/' + path + '" { capabilities = ["read"] }' for path in paths)
        if role in policies and run("policy", "read", role).strip() != policy.strip():
            raise ValueError("Existing policy differs; choose a new role name")
        if role in existing_roles:
            current = json.loads(run("read", "-format=json", "auth/" + auth + "/role/" + role))["data"]
            if set(current.get("bound_service_account_names") or []) != {account} or set(current.get("bound_service_account_namespaces") or []) != {namespace} or set(current.get("token_policies") or []) - {"default"} != {role}:
                raise ValueError("Existing role differs; choose a new role name")
        prepared.append((role, namespace, account, policy))
    changed = False
    if "file/" not in audits:
        run("audit", "enable", "file", "file_path=" + audit_path)
        changed = True
    if mount + "/" not in mounts:
        run("secrets", "enable", "-path=" + mount, "-version=2", "kv")
        changed = True
    if auth + "/" not in auths:
        run("auth", "enable", "-path=" + auth, "kubernetes")
        changed = True
    if needs_auth_config:
        run("write", "auth/" + auth + "/config", "kubernetes_host=" + host, "kubernetes_ca_cert=@" + ca, "token_reviewer_jwt=@" + reviewer)
        changed = True
    for role, namespace, account, policy in prepared:
        if role not in policies:
            run("policy", "write", role, "-", stdin=policy)
            changed = True
        if role not in existing_roles:
            run("write", "auth/" + auth + "/role/" + role, "bound_service_account_names=" + account,
                "bound_service_account_namespaces=" + namespace, "token_policies=" + role, "token_ttl=1h")
            changed = True
    print(json.dumps({"changed": changed, "roles": len(prepared)}))


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, KeyError, TypeError, RuntimeError) as error:
        print("Provisioning stopped: " + str(error), file=sys.stderr)
        sys.exit(1)
