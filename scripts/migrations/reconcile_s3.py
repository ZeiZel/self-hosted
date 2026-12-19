#!/usr/bin/env python3
"""Copy missing S3 objects without overwrites and reconcile byte-level hashes."""
import argparse
import hashlib
import json
import os
import re
import sys
from pathlib import Path
from urllib.parse import urlsplit

CHUNK = 16 * 1024 * 1024
BUCKET = re.compile(r"^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$")


def endpoint(value):
    url = urlsplit(value)
    if url.scheme != "https" or not url.hostname or url.username or url.password or url.query or url.fragment or url.path not in ("", "/"):
        raise ValueError("S3 endpoints must be HTTPS origins without credentials")
    return value.rstrip("/")


def digest(client, bucket, key):
    obj = client.get_object(Bucket=bucket, Key=key)
    stream = obj["Body"]
    h = hashlib.sha256()
    try:
        for chunk in iter(lambda: stream.read(CHUNK), b""):
            h.update(chunk)
    finally:
        stream.close()
    return h.hexdigest()


def inventory(client, bucket):
    objects = {}
    for page in client.get_paginator("list_objects_v2").paginate(Bucket=bucket):
        for item in page.get("Contents", []):
            objects[item["Key"]] = item["Size"]
    return objects


def copy_one(source, target, source_bucket, target_bucket, key):
    src = source.get_object(Bucket=source_bucket, Key=key)
    body = src["Body"]
    attrs = {k: src[k] for k in ("ContentType", "ContentEncoding", "ContentLanguage", "CacheControl", "ContentDisposition", "Expires", "Metadata") if k in src}
    try:
        first = body.read(CHUNK)
        if not first:
            target.put_object(Bucket=target_bucket, Key=key, Body=b"", IfNoneMatch="*", **attrs)
            return
        upload = target.create_multipart_upload(Bucket=target_bucket, Key=key, **attrs)
        upload_id = upload["UploadId"]
        parts = []
        try:
            chunk = first
            while chunk:
                number = len(parts) + 1
                response = target.upload_part(Bucket=target_bucket, Key=key, UploadId=upload_id, PartNumber=number, Body=chunk)
                parts.append({"PartNumber": number, "ETag": response["ETag"]})
                chunk = body.read(CHUNK)
            target.complete_multipart_upload(Bucket=target_bucket, Key=key, UploadId=upload_id, MultipartUpload={"Parts": parts}, IfNoneMatch="*")
        except Exception:
            target.abort_multipart_upload(Bucket=target_bucket, Key=key, UploadId=upload_id)
            raise
    finally:
        body.close()


def main():
    p = argparse.ArgumentParser()
    for name in ("source-endpoint", "target-endpoint", "source-bucket", "target-bucket", "source-profile", "target-profile", "report"):
        p.add_argument("--" + name, required=True)
    p.add_argument("--apply", action="store_true")
    p.add_argument("--writes-paused", action="store_true")
    args = p.parse_args()
    src_url, dst_url = endpoint(args.source_endpoint), endpoint(args.target_endpoint)
    if not BUCKET.fullmatch(args.source_bucket) or not BUCKET.fullmatch(args.target_bucket):
        raise ValueError("Invalid bucket name")
    if src_url == dst_url and args.source_bucket == args.target_bucket:
        raise ValueError("Source and target must differ")
    if args.apply and not args.writes_paused:
        raise ValueError("Pause source and destination writes before copying")
    import boto3
    source = boto3.Session(profile_name=args.source_profile).client("s3", endpoint_url=src_url)
    target = boto3.Session(profile_name=args.target_profile).client("s3", endpoint_url=dst_url)
    for client, bucket in ((source, args.source_bucket), (target, args.target_bucket)):
        if client.get_bucket_versioning(Bucket=bucket).get("Status"):
            raise ValueError("Versioned buckets require a version-aware transfer")
    report_path = Path(args.report)
    fd = os.open(report_path, os.O_CREAT | os.O_EXCL | os.O_WRONLY | os.O_NOFOLLOW, 0o600)
    report = {"status": "in_progress", "copied": 0, "matched": 0, "mismatched": [], "missing": [], "extra": [], "writesPaused": args.writes_paused}
    def save():
        os.lseek(fd, 0, os.SEEK_SET)
        os.ftruncate(fd, 0)
        os.write(fd, (json.dumps(report, sort_keys=True) + "\n").encode())
        os.fsync(fd)
    try:
        save()
        original = inventory(source, args.source_bucket)
        existing = inventory(target, args.target_bucket)
        report["sourceCount"] = len(original)
        report["targetCountBefore"] = len(existing)
        report["extra"] = [hashlib.sha256(key.encode()).hexdigest() for key in sorted(set(existing) - set(original))]
        for key in sorted(original):
            identifier = hashlib.sha256(key.encode()).hexdigest()
            if key not in existing:
                if not args.apply:
                    report["missing"].append(identifier)
                    continue
                copy_one(source, target, args.source_bucket, args.target_bucket, key)
                report["copied"] += 1
            if digest(source, args.source_bucket, key) != digest(target, args.target_bucket, key):
                report["mismatched"].append(identifier)
            else:
                report["matched"] += 1
            save()
        after = inventory(source, args.source_bucket)
        final = inventory(target, args.target_bucket)
        report["sourceChanged"] = after != original
        report["targetCountAfter"] = len(final)
        report["extra"] = [hashlib.sha256(key.encode()).hexdigest() for key in sorted(set(final) - set(original))]
        report["missing"] = [hashlib.sha256(key.encode()).hexdigest() for key in sorted(set(original) - set(final))]
        report["status"] = "reconciled" if args.writes_paused and not report["sourceChanged"] and not report["missing"] and not report["mismatched"] and not report["extra"] else "differences"
        save()
    except Exception:
        report["status"] = "failed"
        save()
        raise
    finally:
        os.close(fd)
    print("S3 transfer report: " + report["status"])
    return 0 if report["status"] == "reconciled" else 1


if __name__ == "__main__":
    try:
        sys.exit(main())
    except Exception:
        print("S3 transfer stopped; inspect the protected report and provider health", file=sys.stderr)
        sys.exit(1)
