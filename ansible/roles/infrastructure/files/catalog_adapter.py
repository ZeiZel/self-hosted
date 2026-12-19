#!/usr/bin/env python3
"""Translate explicitly linked local catalog packages into Helmfile app values."""
import argparse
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
    selected = {}
    for item in plan["releases"]:
        if item["name"] in selected:
            raise ValueError("This Helmfile adapter needs unique release names")
        selected[item["name"]] = item["namespace"]
    root = Path(args.root).resolve()
    legacy = {}
    for path in sorted((root / "apps").glob("*.yaml")):
        data = yaml.safe_load(path.read_text(encoding="utf-8-sig")) or {}
        for name, app in (data.get("apps") or {}).items():
            if name in legacy:
                raise ValueError("Duplicate legacy release: " + name)
            legacy[name] = app
    apps = {}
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
        if source.get("type") != "local":
            if origin is not None:
                raise ValueError("Linked legacy releases require a local chart: " + name)
            print("Skipped unsupported catalog source for " + name)
            continue
        chart = (manifest.parent / source.get("path", ".")).resolve()
        if not chart.is_relative_to(manifest.parent.resolve()) or not (chart / "Chart.yaml").is_file():
            raise ValueError("Local chart must be inside package: " + name)
        chart_data = yaml.safe_load((chart / "Chart.yaml").read_text(encoding="utf-8-sig"))
        if str(chart_data.get("version")) != str(metadata["version"]):
            raise ValueError("Package and chart versions differ: " + name)
        deployment = spec.get("deployment") or {}
        namespace = deployment.get("namespace") or (legacy.get(name) or {}).get("namespace") or selected[name]
        if not isinstance(namespace, str) or not NAME.fullmatch(namespace):
            raise ValueError("Invalid namespace: " + name)
        if name in legacy and legacy[name].get("namespace") != namespace:
            raise ValueError("Linked legacy namespace differs: " + name)
        if namespace != selected[name]:
            raise ValueError("Namespace in the plan differs from the package: " + name)
        needs = (legacy.get(name) or {}).get("needs", [])
        apps[name] = {"repo": "catalog", "chart": "./" + chart.relative_to(root).as_posix(),
                      "namespace": namespace, "version": str(metadata["version"]), "needs": needs}
    target = Path(args.output).resolve()
    generated = (root / ".selfhost-generated").resolve()
    if not target.is_relative_to(generated):
        raise ValueError("Output must be in .selfhost-generated")
    target.parent.mkdir(parents=True, mode=0o700, exist_ok=True)
    fd, tmp = tempfile.mkstemp(dir=target.parent, prefix=".catalog-")
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as out:
            json.dump({"apps": apps}, out, sort_keys=True)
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
