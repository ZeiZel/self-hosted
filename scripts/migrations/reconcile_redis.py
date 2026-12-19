#!/usr/bin/env python3
"""Copy missing standalone Redis keys and reconcile without overwriting data."""
import argparse
import hashlib
import json
import os
import re
import stat
import sys
from pathlib import Path

NAME = re.compile(r"^[A-Za-z0-9][A-Za-z0-9.-]*$")


def secure_json(path):
    fd = os.open(path, os.O_RDONLY | os.O_NOFOLLOW)
    info = os.fstat(fd)
    if not stat.S_ISREG(info.st_mode) or info.st_uid != os.geteuid() or info.st_mode & 0o077:
        os.close(fd)
        raise ValueError("Credentials must be a private regular file owned by the current user")
    with os.fdopen(fd, encoding="utf-8-sig") as f:
        return json.load(f)


def file_sha256(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(1024 * 1024), b""):
            h.update(chunk)
    return h.hexdigest()


def main():
    p = argparse.ArgumentParser()
    p.add_argument("--credentials", required=True)
    p.add_argument("--report", required=True)
    p.add_argument("--backup", default="")
    p.add_argument("--backup-sha256", default="")
    p.add_argument("--apply", action="store_true")
    p.add_argument("--writes-paused", action="store_true")
    args = p.parse_args()
    if args.apply:
        if not args.writes_paused or not re.fullmatch(r"[a-f0-9]{64}", args.backup_sha256) or not args.backup:
            raise ValueError("Copy requires paused writers and a checksum-verified backup")
        if file_sha256(args.backup) != args.backup_sha256:
            raise ValueError("Backup checksum does not match")
    config = secure_json(args.credentials)
    import redis
    def connect(spec):
        if set(spec) != {"host", "port", "username", "password", "caFile", "database"}:
            raise ValueError("Invalid Redis connection fields")
        if not NAME.fullmatch(spec["host"]) or not isinstance(spec["port"], int) or not 1 <= spec["port"] <= 65535:
            raise ValueError("Invalid Redis endpoint")
        if not spec["username"] or not spec["password"] or not os.path.isfile(spec["caFile"]):
            raise ValueError("Redis credentials and CA are required")
        if not isinstance(spec["database"], int) or not 0 <= spec["database"] <= 15:
            raise ValueError("Invalid Redis database")
        client = redis.Redis(host=spec["host"], port=spec["port"], username=spec["username"], password=spec["password"],
                             db=spec["database"], ssl=True, ssl_cert_reqs="required", ssl_check_hostname=True,
                             ssl_ca_certs=spec["caFile"], socket_connect_timeout=10, socket_timeout=60)
        if client.info("cluster").get("cluster_enabled", 0):
            raise ValueError("Cluster mode requires a cluster-aware migration")
        return client
    source_spec, dest_spec = config["source"], config["target"]
    if (source_spec["host"], source_spec["port"], source_spec["database"]) == (dest_spec["host"], dest_spec["port"], dest_spec["database"]):
        raise ValueError("Source and target must differ")
    source, dest = connect(source_spec), connect(dest_spec)
    fd = os.open(Path(args.report), os.O_CREAT | os.O_EXCL | os.O_WRONLY | os.O_NOFOLLOW, 0o600)
    report = {"status": "in_progress", "copied": 0, "matched": 0, "missing": [], "mismatched": [], "extra": [], "writesPaused": args.writes_paused}
    def save():
        os.lseek(fd, 0, os.SEEK_SET)
        os.ftruncate(fd, 0)
        os.write(fd, (json.dumps(report, sort_keys=True) + "\n").encode())
        os.fsync(fd)
    try:
        save()
        keys = set(source.scan_iter(count=500))
        target_keys = set(dest.scan_iter(count=500))
        report["sourceCount"] = len(keys)
        report["targetCountBefore"] = len(target_keys)
        for key in sorted(keys):
            identifier = hashlib.sha256(key).hexdigest()
            payload = source.dump(key)
            ttl = source.pttl(key)
            if payload is None or ttl == -2:
                report["mismatched"].append(identifier)
                continue
            if key not in target_keys:
                if not args.apply:
                    report["missing"].append(identifier)
                    continue
                dest.restore(key, max(1, ttl) if ttl >= 0 else 0, payload, replace=False)
                report["copied"] += 1
            other = dest.dump(key)
            other_ttl = dest.pttl(key)
            if other != payload or (ttl == -1) != (other_ttl == -1) or (ttl >= 0 and (other_ttl < 0 or abs(source.pttl(key) - other_ttl) > 10000)):
                report["mismatched"].append(identifier)
            else:
                report["matched"] += 1
            save()
        final_source = set(source.scan_iter(count=500))
        final_target = set(dest.scan_iter(count=500))
        report["sourceChanged"] = final_source != keys
        report["missing"] = [hashlib.sha256(key).hexdigest() for key in sorted(keys - final_target)]
        report["extra"] = [hashlib.sha256(key).hexdigest() for key in sorted(final_target - keys)]
        report["status"] = "reconciled" if args.writes_paused and not report["sourceChanged"] and not report["missing"] and not report["mismatched"] and not report["extra"] else "differences"
        save()
    except Exception:
        report["status"] = "failed"
        save()
        raise
    finally:
        os.close(fd)
        source.close()
        dest.close()
    print("Redis transfer report: " + report["status"])
    return 0 if report["status"] == "reconciled" else 1


if __name__ == "__main__":
    try:
        sys.exit(main())
    except Exception:
        print("Redis transfer stopped; inspect the protected report and provider health", file=sys.stderr)
        sys.exit(1)
