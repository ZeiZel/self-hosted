#!/usr/bin/env python3
"""Translate explicitly linked local catalog packages into Helmfile app values."""
import argparse
import hashlib
import json
import os
import re
import tempfile
from pathlib import Path
import yaml
from chart_review import verify_chart_review

NAME = re.compile(r"^[a-z0-9](?:[-a-z0-9]*[a-z0-9])?$")


def main():
    p = argparse.ArgumentParser()
    p.add_argument("--root", required=True)
    p.add_argument("--output", required=True)
    p.add_argument("--plan", required=True, type=Path)
    args = p.parse_args()
    plan = json.loads(args.plan.read_text(encoding="utf-8"))
    root = Path(args.root).resolve()
    lock = (root / plan["lockfile"]).resolve(strict=True)
    if not lock.is_relative_to(root) or hashlib.sha256(lock.read_bytes()).hexdigest() != plan["checksum"]:
        raise ValueError("Invalid catalog plan lock")
    locked = json.loads(lock.read_bytes())
    if locked["releases"] != plan["releases"]:
        raise ValueError("Plan release selection differs from the lock")
    indexed = {record["id"]: record for record in locked["packages"]}
    selected = {}
    seen = set()
    for item in plan["releases"]:
        name = item["name"]
        namespace = item["namespace"]
        key = namespace + "/" + name
        if key in seen or not NAME.fullmatch(name) or not NAME.fullmatch(namespace):
            raise ValueError("Invalid or duplicate release identity")
        seen.add(key)
        package = indexed[key]
        selected.setdefault(package["package"], []).append((item, package))
    legacy = {}
    for path in sorted((root / "apps").glob("*.yaml")):
        data = yaml.safe_load(path.read_text(encoding="utf-8-sig")) or {}
        for name, app in (data.get("apps") or {}).items():
            if name in legacy and legacy[name] != app:
                raise ValueError("Conflicting duplicate legacy release: " + name)
            legacy[name] = app
    apps = {}
    instances = []
    catalog = root / "catalog"
    for manifest in sorted(catalog.glob("*/selfhost.yaml")):
        package = yaml.safe_load(manifest.read_text(encoding="utf-8-sig"))
        if package.get("apiVersion") != "selfhost.io/v1alpha1" or package.get("kind") != "Application":
            raise ValueError("Unsupported catalog manifest: " + str(manifest))
        metadata, spec = package["metadata"], package["spec"]
        name = metadata["name"]
        if not isinstance(name, str) or not NAME.fullmatch(name) or name != manifest.parent.name or name in apps:
            raise ValueError("Invalid or duplicated package name")
        if name not in selected:
            continue
        if metadata.get("imported") is True:
            verify_chart_review(manifest.parent)
        if not manifest.resolve().is_relative_to(catalog.resolve()):
            raise ValueError("Catalog link escapes the package directory")
        origin = metadata.get("legacyOrigin")
        if name in legacy and origin != name:
            raise ValueError("Legacy collision requires matching metadata.legacyOrigin: " + name)
        if name not in legacy and origin is not None:
            raise ValueError("Legacy origin does not exist: " + name)
        source = spec["source"]
        if source.get("type") == "legacy":
            if origin != name or name not in legacy:
                raise ValueError("Invalid legacy origin")
            for item, _ in selected[name]:
                if item["name"] != name or item["namespace"] != legacy[name]["namespace"]:
                    raise ValueError("Legacy release mapping is not portable")
            continue
        if source.get("type") != "local":
            if origin is not None:
                raise ValueError("Linked legacy releases require a local chart: " + name)
            raise ValueError("Unsupported catalog source for " + name + ": " + str(source.get("type")))
        chart = (manifest.parent / source.get("path", ".")).resolve()
        if not chart.is_relative_to(manifest.parent.resolve()) or not (chart / "Chart.yaml").is_file():
            raise ValueError("Local chart must be inside package: " + name)
        for item, record in selected[name]:
            release = item["name"]
            selected_chart = chart
            if item.get("chart"):
                digest = item.get("chartDigest", "")
                if not re.fullmatch(r"[a-f0-9]{64}", digest):
                    raise ValueError("Invalid reviewed chart digest")
                selected_chart = (root / item["chart"]).resolve(strict=True)
                expected = (manifest.parent / "versions" / digest).resolve(strict=True)
                if selected_chart != expected or not selected_chart.is_relative_to(manifest.parent.resolve()):
                    raise ValueError("Invalid reviewed chart path")
                verify_chart_review(selected_chart)
                review = json.loads((selected_chart / ".selfhost-review.json").read_text(encoding="utf-8"))
                if review.get("digest") != digest:
                    raise ValueError("Reviewed chart digest does not match the plan")
                origin = item.get("chartOrigin")
                if origin is not None:
                    path = (root / origin["path"]).resolve(strict=True)
                    expected_origin = (manifest.parent / "origins" / (digest + ".json")).resolve(strict=True)
                    if path != expected_origin or not path.is_relative_to(manifest.parent.resolve()) or hashlib.sha256(path.read_bytes()).hexdigest() != origin["checksum"]:
                        raise ValueError("Signed source origin differs from the plan")
            elif str(record["version"]) != str(metadata["version"]):
                raise ValueError("The exact chart version is not available for " + release)
            chart_data = yaml.safe_load((selected_chart / "Chart.yaml").read_text(encoding="utf-8-sig"))
            if str(chart_data.get("version")) != str(record["version"]):
                raise ValueError("Selected chart version differs from the lock: " + release)
            if release in legacy and (name != release or item["namespace"] != legacy[release]["namespace"]):
                raise ValueError("Catalog release collides with a managed legacy app")
            values = {"repo": "catalog", "chart": "./" + selected_chart.relative_to(root).as_posix(),
                      "namespace": item["namespace"], "version": str(record["version"]), "needs": item["needs"]}
            if release in legacy:
                apps[release] = values
            else:
                instances.append(dict(values, name=release))
    if any(name not in legacy and not (catalog / name / "selfhost.yaml").is_file() for name in selected):
        raise ValueError("Missing selected application descriptor")
    target = Path(args.output).resolve()
    generated = (root / ".selfhost-generated").resolve()
    if not target.is_relative_to(generated):
        raise ValueError("Output must be in .selfhost-generated")
    target.parent.mkdir(parents=True, mode=0o700, exist_ok=True)
    fd, tmp = tempfile.mkstemp(dir=target.parent, prefix=".catalog-")
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as out:
            json.dump({"apps": apps, "selfhostCatalogInstances": instances}, out, sort_keys=True)
        os.replace(tmp, target)
    finally:
        if os.path.exists(tmp):
            os.unlink(tmp)
    print("Prepared %d catalog releases" % len(apps))


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, TypeError, KeyError, yaml.YAMLError) as error:
        raise SystemExit("Catalog adapter stopped: " + str(error))
