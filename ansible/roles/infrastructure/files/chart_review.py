#!/usr/bin/env python3
"""Verify a reviewed imported chart is byte-for-byte unchanged."""
import hashlib
import json
import os
import re
from pathlib import Path


def verify_chart_review(directory):
    root = Path(directory)
    record = root / ".selfhost-review.json"
    if record.is_symlink() or not record.is_file() or record.stat().st_size > 1048576:
        raise ValueError("Imported chart review is missing or invalid")
    report = json.loads(record.read_text(encoding="utf-8"))
    if report.get("rendered") is not True or report.get("approved") is not True or report.get("blockers"):
        raise ValueError("Imported chart has not passed review")
    expected = report.get("digest")
    if not isinstance(expected, str) or not re.fullmatch(r"[a-f0-9]{64}", expected):
        raise ValueError("Imported chart review digest is invalid")
    digest = hashlib.sha256()
    count = 0
    total = 0

    def visit(directory):
        nonlocal count, total
        for item in sorted(os.scandir(directory), key=lambda entry: entry.name.encode("utf-8")):
            path = Path(item.path)
            if item.is_symlink():
                raise ValueError("Imported chart contains a link")
            if item.is_dir(follow_symlinks=False):
                visit(path)
                continue
            if not item.is_file(follow_symlinks=False):
                raise ValueError("Imported chart contains a special file")
            name = path.relative_to(root).as_posix()
            if name in ("selfhost.yaml", ".selfhost-review.json"):
                continue
            before = path.stat()
            count += 1
            total += before.st_size
            if count > 10000 or total > 100 * 1024 * 1024:
                raise ValueError("Imported chart exceeds review limits")
            digest.update(name.encode("utf-8"))
            digest.update(b"\0")
            file_digest = hashlib.sha256()
            with path.open("rb") as stream:
                while True:
                    chunk = stream.read(1024 * 1024)
                    if not chunk:
                        break
                    file_digest.update(chunk)
            after = path.stat()
            if before.st_size != after.st_size or before.st_mtime_ns != after.st_mtime_ns:
                raise ValueError("Imported chart changed while verifying")
            digest.update(file_digest.digest())

    visit(root)
    if digest.hexdigest() != expected:
        raise ValueError("Imported chart changed after review")
