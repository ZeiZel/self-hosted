#!/usr/bin/env python3
"""Run an approved Ansible plan only inside its maintenance window."""
import argparse
import datetime as dt
import hashlib
import fcntl
import json
import os
import subprocess
import sys
from pathlib import Path
from zoneinfo import ZoneInfo


def main():
    p = argparse.ArgumentParser()
    p.add_argument("config")
    args = p.parse_args()
    with open(args.config, encoding="utf-8-sig") as f:
        c = json.load(f)
    plan_path = Path(c["plan"]).resolve(strict=True)
    digest = hashlib.sha256(plan_path.read_bytes()).hexdigest()
    if digest != c["approvedPlanSha256"]:
        raise ValueError("Plan differs from approved plan")
    now = dt.datetime.now(dt.timezone.utc)
    local = now.astimezone(ZoneInfo(c["timezone"]))
    if local.weekday() not in c["weekdays"]:
        return 0
    start = dt.time.fromisoformat(c["start"])
    end = dt.time.fromisoformat(c["end"])
    current = local.time().replace(tzinfo=None)
    if start >= end:
        raise ValueError("Maintenance window must start and end on the same day")
    if not start <= current < end:
        return 0
    end_at = dt.datetime.combine(local.date(), end, tzinfo=local.tzinfo)
    if (end_at - local).total_seconds() < int(c.get("minimumRemainingSeconds", 900)):
        return 0
    with open(c["backupReport"], encoding="utf-8-sig") as f:
        backup = json.load(f)
    created = dt.datetime.fromisoformat(backup["completedAt"].replace("Z", "+00:00"))
    if created.tzinfo is None or backup.get("status") != "completed" or not backup.get("independentCopy"):
        raise ValueError("A completed independent backup is required")
    age = (now - created.astimezone(dt.timezone.utc)).total_seconds()
    if age < 0 or age > int(c["maxBackupAgeSeconds"]):
        raise ValueError("Backup report is stale")
    ansible_dir = Path(c["ansibleDirectory"]).resolve(strict=True)
    inventory = Path(c["inventory"]).resolve(strict=True)
    state = str(Path(c["state"]).resolve())
    extra = json.dumps({"selfhost_plan_path": str(plan_path), "selfhost_plan_state_path": state,
                        "selfhost_plan_digest": digest,
                        "catalog_adapter_enabled": c.get("catalogAdapter") is True})
    lock_path = Path(state + ".schedule.lock")
    lock_path.parent.mkdir(parents=True, mode=0o700, exist_ok=True)
    fd = os.open(lock_path, os.O_CREAT | os.O_RDWR | os.O_NOFOLLOW, 0o600)
    with os.fdopen(fd, "w") as lock:
        try:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            raise ValueError("Another scheduled deployment is already running")
        result = subprocess.run(["ansible-playbook", "-i", str(inventory), "all.yml", "--tags", "infrastructure,plan", "--extra-vars", extra], cwd=ansible_dir)
        return result.returncode


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (OSError, ValueError, TypeError, KeyError) as error:
        print("Scheduled deployment deferred: " + str(error), file=sys.stderr)
        sys.exit(1)
