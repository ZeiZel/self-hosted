#!/usr/bin/env python3
"""Provision narrowly scoped OpenBao Kubernetes roles from a JSON manifest.

The server must already be initialized and unsealed. Authentication is taken
from BAO_ADDR and BAO_TOKEN; the token is never passed on the command line.
"""
import argparse
import json
import os
import re
import subprocess
import sys

NAME = re.compile(r"^[a-z0-9](?:[-a-z0-9]*[a-z0-9])?$")
PATH = re.compile(r"^[a-zA-Z0-9_/-]+$")


def run(*args, stdin=None):
    p = subprocess.run(["bao", *args], input=stdin, text=True,
                       stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    if p.returncode:
        raise RuntimeError("OpenBao operation failed: " + " ".join(args[:2]))
    return p.stdout


def valid(value, pattern, field):
    if not isinstance(value, str) or not pattern.fullmatch(value) or ".." in value:
        raise ValueError("Invalid " + field)
    return value


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("manifest", help="JSON manifest of workloads and secret paths")
    args = parser.parse_args()
    if not os.environ.get("BAO_ADDR") or not os.environ.get("BAO_TOKEN"):
        raise ValueError("BAO_ADDR and BAO_TOKEN must be set")
    with open(args.manifest, encoding="utf-8") as source:
        config = json.load(source)
    mount = valid(config.get("mount", "secret"), NAME, "mount")
    auth = valid(config.get("auth", "kubernetes"), NAME, "auth mount")
    workloads = config["workloads"]
    if not isinstance(workloads, list) or not workloads:
        raise ValueError("At least one workload is required")
    entries = []
    seen = set()
    for item in workloads:
        role = valid(item["role"], NAME, "role")
        namespace = valid(item["namespace"], NAME, "namespace")
        account = valid(item["serviceAccount"], NAME, "service account")
        paths = item["paths"]
        if role in seen or not isinstance(paths, list) or not paths:
            raise ValueError("Roles must be unique and have at least one path")
        seen.add(role)
        checked = [valid(p, PATH, "secret path").strip("/") for p in paths]
        if any(not p or "//" in p for p in checked):
            raise ValueError("Invalid secret path")
        entries.append((role, namespace, account, checked))
    audit_path = config.get("auditFile", "/openbao/audit/audit.log")
    if not isinstance(audit_path, str) or not audit_path.startswith("/openbao/audit/") or ".." in audit_path:
        raise ValueError("Audit file must be inside /openbao/audit")
    kube = config["kubernetes"]
    host = kube["host"]
    if not isinstance(host, str) or not host.startswith("https://"):
        raise ValueError("Kubernetes host must use HTTPS")
    ca = os.path.abspath(kube["caFile"])
    reviewer = os.path.abspath(kube["reviewerTokenFile"])
    if not os.path.isfile(ca) or not os.path.isfile(reviewer):
        raise ValueError("Kubernetes CA and reviewer token files must exist")
    audits = json.loads(run("audit", "list", "-format=json"))
    if "file/" not in audits:
        run("audit", "enable", "file", "file_path=" + audit_path)
    elif audits["file/"].get("type") != "file":
        raise ValueError("Existing file audit device has a different type")
    mounts = json.loads(run("secrets", "list", "-format=json"))
    if mount + "/" not in mounts:
        run("secrets", "enable", "-path=" + mount, "-version=2", "kv")
    elif mounts[mount + "/"].get("type") != "kv" or mounts[mount + "/"].get("options", {}).get("version") != "2":
        raise ValueError("Existing secret mount is not KV v2")
    auths = json.loads(run("auth", "list", "-format=json"))
    if auth + "/" not in auths:
        run("auth", "enable", "-path=" + auth, "kubernetes")
    elif auths[auth + "/"].get("type") != "kubernetes":
        raise ValueError("Existing auth mount is not Kubernetes")
    run("write", "auth/" + auth + "/config", "kubernetes_host=" + host,
        "kubernetes_ca_cert=@" + ca, "token_reviewer_jwt=@" + reviewer)
    for role, namespace, account, paths in entries:
        policy = "\n".join('path "' + mount + '/data/' + path + '" { capabilities = ["read"] }' for path in paths)
        run("policy", "write", role, "-", stdin=policy)
        run("write", "auth/" + auth + "/role/" + role,
            "bound_service_account_names=" + account,
            "bound_service_account_namespaces=" + namespace,
            "token_policies=" + role, "token_ttl=1h")
        print("Configured role " + role + " for " + namespace + "/" + account)


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, KeyError, RuntimeError, json.JSONDecodeError) as error:
        print("Provisioning stopped: " + str(error), file=sys.stderr)
        sys.exit(1)
