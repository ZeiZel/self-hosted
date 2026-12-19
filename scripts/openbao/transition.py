"""Inventory a role manifest and prepare owner-reviewed rotations. Never read secret values."""
import argparse
import datetime
import json
import os
import re
import stat
import subprocess
import sys
from pathlib import Path

IDENTIFIER = re.compile(r"[A-Za-z0-9][A-Za-z0-9._@-]{0,127}")


def identifier(value):
    if not IDENTIFIER.fullmatch(value):
        raise ValueError("invalid identity")
    return value


def metadata(provider, path):
    env = os.environ.copy()
    prefix = "BAO" if provider == "bao" else "VAULT"
    if (not env.get(prefix + "_ADDR", "").startswith("https://")
            or env.get(prefix + "_SKIP_VERIFY", "").lower() not in ("", "false", "0")):
        raise ValueError("a verified HTTPS provider is required")
    try:
        p = subprocess.run([provider, "kv", "metadata", "get", "-format=json", path],
                           capture_output=True, timeout=15, env=env)
        if p.returncode:
            error = p.stderr.lower()
            if b"permission denied" in error or b"code: 403" in error:
                return "denied"
            if b"no value found" in error or b"code: 404" in error:
                return "missing"
            return "unavailable"
        data = json.loads(p.stdout)["data"]
        version = data["versions"][str(data["current_version"])]
        return "missing" if version.get("destroyed") or version.get("deletion_time") else "present"
    except (OSError, KeyError, ValueError, TypeError, subprocess.TimeoutExpired):
        return "unavailable"


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("manifest", type=Path)
    parser.add_argument("--actor", required=True, type=identifier)
    parser.add_argument("--provider", choices=["bao", "vault"])
    parser.add_argument("--audit", required=True)
    args = parser.parse_args()
    cfg = json.loads(args.manifest.read_bytes())
    mount = identifier(cfg.get("mount", "secret"))
    rows = []
    for item in cfg["workloads"]:
        owner = identifier(item["owner"])
        account = identifier(item["serviceAccount"])
        scope = identifier(item["namespace"]) + "/" + account
        role = identifier(item["role"])
        for path in item["paths"]:
            ref = mount + "/" + "/".join(identifier(part) for part in path.split("/"))
            state = metadata(args.provider, ref) if args.provider else "inventory"
            rows.append(dict(owner=owner, scope=scope, role=role, reference=ref, decision=state,
                             action="reissue externally" if item.get("previouslyExposed") else "review current version"))
    if not rows:
        raise ValueError("empty manifest")
    fd = os.open(args.audit, os.O_APPEND | os.O_CREAT | os.O_WRONLY | os.O_NOFOLLOW, 0o600)
    with os.fdopen(fd, "a") as out:
        info = os.fstat(fd)
        if not stat.S_ISREG(info.st_mode) or info.st_uid != os.getuid() or info.st_mode & 0o077:
            raise ValueError("private audit log required")
        for row in rows:
            print(json.dumps({**row, "actor": args.actor, "time": datetime.datetime.now(datetime.timezone.utc).isoformat(),
                              "reason": "consumer migration preflight"}), file=out)
    print(json.dumps({"consumers": rows, "cutover": [
        "Issue replacement credentials directly into the target mount",
        "Bind a new role to the destination service account and switch one consumer",
        "Confirm application access and retain the prior binding for rollback",
        "Have the credential owner revoke the previous version after acceptance"]}))
    return 2 if any(r["decision"] not in ("present", "inventory") for r in rows) else 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (ValueError, KeyError, TypeError, OSError):
        sys.exit("Unable to record the rotation inventory. Check the owner, role, paths and audit permissions.")
