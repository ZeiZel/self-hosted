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
import urllib.request
import urllib.parse
import re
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
    repository = c["backupRepository"]
    password_file = Path(c["backupPasswordFile"]).resolve(strict=True)
    snapshot_id = c["backupSnapshot"]
    if not isinstance(repository, str) or not repository or "@" in repository or "?" in repository:
        raise ValueError("Invalid backup repository reference")
    if not isinstance(snapshot_id, str) or len(snapshot_id) != 64 or any(ch not in "0123456789abcdef" for ch in snapshot_id):
        raise ValueError("A full independent snapshot ID is required")
    probe = subprocess.run(["restic", "--repo", repository, "--password-file", str(password_file), "snapshots", "--json"],
                           stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
    if probe.returncode:
        raise ValueError("Independent backup destination is unavailable")
    snapshots = json.loads(probe.stdout)
    matches = [item for item in snapshots if item.get("id") == snapshot_id]
    if len(matches) != 1:
        raise ValueError("Independent backup snapshot is unavailable")
    snapshot_time = dt.datetime.fromisoformat(matches[0]["time"].replace("Z", "+00:00"))
    if snapshot_time.tzinfo is None or not 0 <= (now - snapshot_time.astimezone(dt.timezone.utc)).total_seconds() <= int(c["maxBackupAgeSeconds"]):
        raise ValueError("Independent backup snapshot is stale")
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
        status = "applied" if result.returncode == 0 else "failed"
        event = {"at": now.isoformat(), "status": status, "backup": snapshot_id,
                 "plan": digest, "resume": state, "health": "pending independent observation"}
        fd = os.open(state + ".history", os.O_CREAT | os.O_APPEND | os.O_WRONLY | os.O_NOFOLLOW, 0o600)
        with os.fdopen(fd, "a") as log:
            log.write(json.dumps(event) + "\n")
        if c.get("telegramTokenFile") and c.get("telegramChatID"):
            try:
                token = Path(c["telegramTokenFile"]).read_text().strip()
                if not re.fullmatch(r"[0-9]+:[a-zA-Z0-9_-]+", token):
                    raise ValueError("Invalid Telegram configuration")
                form = urllib.parse.urlencode({"chat_id": c["telegramChatID"],
                    "text": f"Maintenance {digest[:12]} {status}. Check workload health before proceeding."})
                with urllib.request.urlopen(f"https://api.telegram.org/bot{token}/sendMessage",
                                            data=form.encode(), timeout=10) as response:
                    response.read(1024)
            except Exception:
                print("Maintenance notification unavailable", file=sys.stderr)
        return result.returncode


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (OSError, ValueError, TypeError, KeyError) as error:
        print("Scheduled deployment deferred: " + str(error), file=sys.stderr)
        sys.exit(1)
