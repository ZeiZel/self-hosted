#!/usr/bin/env python3
"""Create a new bucket-scoped SeaweedFS identity set in OpenBao KV v2."""
import argparse
import json
import os
import re
import stat
import subprocess
import sys

NAME = re.compile(r"^[a-z0-9][a-z0-9-]{0,62}$")
BUCKET = re.compile(r"^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$")
PATH = re.compile(r"^[a-zA-Z0-9_/-]+$")


def main():
    p = argparse.ArgumentParser()
    p.add_argument("--credentials", required=True)
    p.add_argument("--vault-target", required=True)
    p.add_argument("--consumer-vault-prefix", default="")
    args = p.parse_args()
    if not os.environ.get("BAO_ADDR", "").startswith("https://") or not os.environ.get("BAO_TOKEN"):
        raise ValueError("An authenticated HTTPS OpenBao endpoint is required")
    if not PATH.fullmatch(args.vault_target) or ".." in args.vault_target:
        raise ValueError("Invalid OpenBao target path")
    if args.consumer_vault_prefix and (not PATH.fullmatch(args.consumer_vault_prefix) or ".." in args.consumer_vault_prefix):
        raise ValueError("Invalid consumer OpenBao prefix")
    fd = os.open(args.credentials, os.O_RDONLY | os.O_NOFOLLOW)
    info = os.fstat(fd)
    if not stat.S_ISREG(info.st_mode) or info.st_uid != os.geteuid() or info.st_mode & 0o077:
        os.close(fd)
        raise ValueError("Credential file must be owned by this user and mode 0600 or stricter")
    with os.fdopen(fd, encoding="utf-8-sig") as f:
        consumers = json.load(f)
    if not isinstance(consumers, list) or not consumers:
        raise ValueError("At least one consumer is required")
    identities = []
    names, buckets, access_keys = set(), set(), set()
    for item in consumers:
        if not isinstance(item, dict) or set(item) != {"name", "bucket", "accessKey", "secretKey"}:
            raise ValueError("Invalid consumer entry")
        name, bucket = item["name"], item["bucket"]
        key, secret = item["accessKey"], item["secretKey"]
        if not isinstance(name, str) or not NAME.fullmatch(name) or not isinstance(bucket, str) or not BUCKET.fullmatch(bucket):
            raise ValueError("Invalid consumer or bucket name")
        if not isinstance(key, str) or not key or not isinstance(secret, str) or not secret:
            raise ValueError("Each consumer requires existing credentials")
        if name in names or bucket in buckets or key in access_keys:
            raise ValueError("Consumer names, buckets and access keys must be distinct")
        names.add(name)
        buckets.add(bucket)
        access_keys.add(key)
        identities.append({"name": name, "credentials": [{"accessKey": key, "secretKey": secret}],
                           "actions": [action + ":" + bucket for action in ("Read", "Write", "List", "Tagging")]})
    if args.consumer_vault_prefix:
        for item in consumers:
            target = args.consumer_vault_prefix.rstrip("/") + "/" + item["name"]
            if target == args.vault_target:
                raise ValueError("Provider and consumer secret paths must be distinct")
        for item in consumers:
            target = args.consumer_vault_prefix.rstrip("/") + "/" + item["name"]
            secret_data = json.dumps({"access_key": item["accessKey"], "secret_key": item["secretKey"]})
            result = subprocess.run(["bao", "kv", "put", "-cas=0", target, "-"], input=secret_data,
                                    stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
            if result.returncode:
                raise RuntimeError("OpenBao refused a consumer path; earlier consumer paths may already exist and require operator reconciliation")
    data = json.dumps({"config": json.dumps({"identities": identities}, separators=(",", ":"))})
    result = subprocess.run(["bao", "kv", "put", "-cas=0", args.vault_target, "-"], input=data,
                            stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
    if result.returncode:
        raise RuntimeError("OpenBao refused creation; check provider availability and that the path is new")
    print("Created scoped S3 identity configuration for %d consumers" % len(identities))


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, TypeError, KeyError, RuntimeError) as error:
        print("S3 identity provisioning stopped: " + str(error), file=sys.stderr)
        sys.exit(1)
