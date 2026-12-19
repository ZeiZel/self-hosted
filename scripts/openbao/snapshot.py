#!/usr/bin/env python3
"""Save an encrypted Raft snapshot without replacing any existing backup."""
import argparse
import hashlib
import json
import os
import subprocess
import sys
import tempfile
from pathlib import Path


def main():
    p = argparse.ArgumentParser()
    p.add_argument("destination")
    args = p.parse_args()
    if not os.environ.get("BAO_ADDR", "").startswith("https://") or not os.environ.get("BAO_TOKEN") or not os.environ.get("BAO_CACERT"):
        raise ValueError("An authenticated HTTPS OpenBao endpoint and CA are required")
    destination = Path(args.destination)
    if not destination.is_absolute() or destination.exists() or destination.is_symlink():
        raise ValueError("Backup destination must be a new absolute path")
    directory = destination.parent.resolve(strict=True)
    if not directory.is_dir():
        raise ValueError("Backup directory is unavailable")
    old_mask = os.umask(0o077)
    fd, temporary = tempfile.mkstemp(prefix=".openbao-snapshot-", dir=directory)
    os.close(fd)
    try:
        result = subprocess.run(["bao", "operator", "raft", "snapshot", "save", temporary], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        if result.returncode:
            raise RuntimeError("OpenBao snapshot failed")
        digest = hashlib.sha256()
        size = 0
        with open(temporary, "rb") as source:
            for block in iter(lambda: source.read(1024 * 1024), b""):
                digest.update(block)
                size += len(block)
        if not size:
            raise RuntimeError("OpenBao returned an empty snapshot")
        os.chmod(temporary, 0o600)
        os.link(temporary, destination)
        print(json.dumps({"bytes": size, "sha256": digest.hexdigest(), "status": "written"}))
    finally:
        os.unlink(temporary)
        os.umask(old_mask)


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, RuntimeError) as error:
        print("OpenBao snapshot stopped: " + str(error), file=sys.stderr)
        sys.exit(1)
