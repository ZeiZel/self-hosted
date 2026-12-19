#!/usr/bin/env python3
"""Execute a pinned, ordered plan through Helmfile; never uninstall releases."""
import argparse
import fcntl
import hashlib
import json
import os
import re
import subprocess
import sys
import tempfile
from pathlib import Path
import yaml
from chart_review import verify_chart_review
import consumer_databases
import identity_gate

NAME = re.compile(r"^[a-z0-9](?:[-a-z0-9]*[a-z0-9])?$")


def command(args, cwd, env, capture=True):
    p = subprocess.run(args, cwd=cwd, env=env, text=True, stdout=subprocess.PIPE,
                       stderr=subprocess.PIPE)
    if p.returncode:
        raise RuntimeError("Command failed: " + args[0] + "; execution stopped")
    return p.stdout if capture else ""


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--plan", required=True)
    parser.add_argument("--digest", required=True)
    parser.add_argument("--kubernetes-path", required=True)
    parser.add_argument("--kubeconfig", required=True)
    parser.add_argument("--state", required=True)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    root = Path(args.kubernetes_path).resolve()
    plan_path = Path(args.plan).resolve()
    raw = plan_path.read_bytes()
    if hashlib.sha256(raw).hexdigest() != args.digest:
        raise ValueError("Plan differs from the exported digest")
    plan = json.loads(raw)
    if (set(plan) - {"options"}) != {"environment", "revision", "context", "lockfile", "checksum", "releases"}:
        raise ValueError("Plan fields do not match the supported schema")
    environment = plan["environment"]
    if not isinstance(environment, str) or not NAME.fullmatch(environment):
        raise ValueError("Invalid environment")
    if not isinstance(plan["revision"], str) or not re.fullmatch(r"[0-9a-f]{40,64}", plan["revision"]):
        raise ValueError("Invalid revision")
    if not isinstance(plan["checksum"], str) or not re.fullmatch(r"[0-9a-f]{64}", plan["checksum"]):
        raise ValueError("Invalid lockfile checksum")
    lock = (root / plan["lockfile"]).resolve()
    if not lock.is_relative_to(root) or not lock.is_file():
        raise ValueError("Lockfile must be inside the Kubernetes directory")
    if hashlib.sha256(lock.read_bytes()).hexdigest() != plan["checksum"]:
        raise ValueError("Lockfile checksum changed")
    locked = json.loads(lock.read_bytes())
    if locked.get("options") != plan.get("options"):
        raise ValueError("Plan settings differ from lockfile")
    for key in ("environment", "revision", "context", "releases"):
        if locked.get(key) != plan[key]:
            raise ValueError("Deployment plan differs from its lockfile")
    try:
        consumers = consumer_databases.bindings(locked)
    except Exception:
        raise ValueError("Configure scoped database provider and consumer credentials via Vault Agent") from None
    releases = plan["releases"]
    if not isinstance(releases, list) or not releases:
        raise ValueError("Plan must contain releases")
    packages = {p["id"]: p for p in locked["packages"]}
    if len(packages) != len(locked["packages"]):
        raise ValueError("Duplicate locked package identity")
    keys = set()
    ordered = []
    for item in releases:
        required = {"name", "namespace", "needs", "valueFiles"}
        optional = {"chart", "chartDigest", "chartOrigin"}
        if not isinstance(item, dict) or not required.issubset(item) or set(item) - required - optional:
            raise ValueError("Invalid release fields")
        name, namespace = item["name"], item["namespace"]
        if not isinstance(name, str) or not NAME.fullmatch(name) or not isinstance(namespace, str) or not NAME.fullmatch(namespace):
            raise ValueError("Invalid release name or namespace")
        record = packages[namespace + "/" + name]
        package = record["package"]
        if not NAME.fullmatch(package):
            raise ValueError("Invalid package identity")
        descriptor = root / "catalog" / package / "selfhost.yaml"
        has_chart = "chart" in item
        if has_chart != ("chartDigest" in item) or ("chartOrigin" in item and not has_chart):
            raise ValueError("Incomplete reviewed chart identity")
        if has_chart:
            chart, digest = item["chart"], item["chartDigest"]
            if os.environ.get("SELFHOST_CATALOG_ENABLED") != "true" or not isinstance(chart, str) or not isinstance(digest, str) or not re.fullmatch(r"[a-f0-9]{64}", digest):
                raise ValueError("Invalid reviewed chart identity")
            expected = root / "catalog" / package / "versions" / digest
            candidate = root / chart
            if candidate != expected or candidate.is_symlink() or not candidate.is_dir() or not candidate.resolve().is_relative_to((root / "catalog" / package).resolve()):
                raise ValueError("Reviewed chart path is invalid")
            verify_chart_review(candidate)
            review = json.loads((candidate / ".selfhost-review.json").read_text(encoding="utf-8"))
            chart_data = yaml.safe_load((candidate / "Chart.yaml").read_text(encoding="utf-8-sig"))
            if review.get("digest") != digest or str(chart_data.get("version")) != str(record["version"]):
                raise ValueError("Reviewed chart differs from the locked version")
            if "chartOrigin" in item:
                origin = item["chartOrigin"]
                if not isinstance(origin, dict) or set(origin) != {"path", "checksum"} or not isinstance(origin["path"], str) or not isinstance(origin["checksum"], str) or not re.fullmatch(r"[a-f0-9]{64}", origin["checksum"]):
                    raise ValueError("Invalid chart origin")
                expected_origin = root / "catalog" / package / "origins" / (digest + ".json")
                origin_path = root / origin["path"]
                if origin_path != expected_origin or origin_path.is_symlink() or not origin_path.is_file() or not origin_path.resolve().is_relative_to((root / "catalog" / package).resolve()) or hashlib.sha256(origin_path.read_bytes()).hexdigest() != origin["checksum"]:
                    raise ValueError("Chart origin differs from the lock")
        if descriptor.exists():
            if descriptor.is_symlink() or not descriptor.resolve().is_relative_to((root / "catalog").resolve()):
                raise ValueError("Catalog descriptor escapes catalog")
            manifest = yaml.safe_load(descriptor.read_text(encoding="utf-8"))
            if (manifest.get("metadata") or {}).get("imported") is True:
                verify_chart_review(descriptor.parent)
        key = namespace + "/" + name
        needs = item["needs"]
        if key in keys or not isinstance(needs, list) or not all(isinstance(n, str) and n in keys for n in needs):
            raise ValueError("Duplicate release or dependency missing from preceding releases")
        values = item["valueFiles"]
        if not isinstance(values, list):
            raise ValueError("valueFiles must be a list")
        flags = []
        value_checks = []
        generated = (root / ".selfhost-generated").resolve()
        for value in values:
            if not isinstance(value, dict) or set(value) != {"path", "checksum"}:
                raise ValueError("Invalid generated value file")
            if not isinstance(value["path"], str) or not isinstance(value["checksum"], str) or not re.fullmatch(r"[0-9a-f]{64}", value["checksum"]):
                raise ValueError("Invalid value file path or checksum")
            candidate = root / value["path"]
            resolved = candidate.resolve()
            if candidate.is_symlink() or not resolved.is_relative_to(generated) or not resolved.is_file():
                raise ValueError("Value file must be a regular file in .selfhost-generated")
            if hashlib.sha256(resolved.read_bytes()).hexdigest() != value["checksum"]:
                raise ValueError("Value file checksum changed")
            flags.extend(["--values", str(resolved)])
            value_checks.append((resolved, value["checksum"]))
        keys.add(key)
        ordered.append((name, namespace, key, flags, value_checks))
    env = dict(os.environ, KUBECONFIG=args.kubeconfig)
    env["SELFHOST_FRESH_INSTALLATION"] = "true" if locked.get("freshInstallation") is True else "false"
    env.pop("SELFHOST_CERTIFICATES_READY", None)
    if command(["git", "rev-parse", "HEAD"], root, env).strip() != plan["revision"]:
        raise ValueError("Plan Git revision is stale")
    if command(["kubectl", "config", "current-context"], root, env).strip() != plan["context"]:
        raise ValueError("Plan Kubernetes context is stale")
    if command(["git", "status", "--porcelain", "--untracked-files=normal", "--", ".", "../ansible"], root, env).strip():
        raise ValueError("Deployment inputs contain uncommitted changes")
    def verify_catalog():
        if env.get("SELFHOST_CATALOG_ENABLED") != "true":
            return
        generated = root / ".selfhost-generated"
        current = generated / "catalog.json"
        if generated.is_symlink() or current.is_symlink() or not current.is_file():
            raise ValueError("Catalog adapter output is missing or unsafe")
        fd, scratch = tempfile.mkstemp(prefix=".catalog-verify-", suffix=".json", dir=generated)
        os.close(fd)
        try:
            command([sys.executable, str(Path(__file__).with_name("catalog_adapter.py")),
                     "--root", str(root), "--plan", str(plan_path), "--output", scratch], root, env)
            if Path(scratch).read_bytes() != current.read_bytes():
                raise ValueError("Catalog adapter output differs from committed sources")
        finally:
            os.unlink(scratch)
    verify_catalog()
    # Activate just the selected, locked releases for this subprocess. Never
    # express unselected releases as installed=false, which would delete them.
    extra_instances = set()
    if env.get("SELFHOST_CATALOG_ENABLED") == "true":
        catalog_output = json.loads((root / ".selfhost-generated" / "catalog.json").read_text(encoding="utf-8"))
        extra_instances = {(r["namespace"], r["name"]) for r in catalog_output.get("selfhostCatalogInstances", [])}
    env["SELFHOST_PLAN_SELECTION"] = json.dumps(
        {r["name"]: {"installed": True, "needs": r["needs"]} for r in releases if (r["namespace"], r["name"]) not in extra_instances},
        sort_keys=True, separators=(",", ":"))
    listed = json.loads(command(["helmfile", "-e", environment, "list", "--output", "json"], root, env))
    if not isinstance(listed, list):
        raise ValueError("Unexpected Helmfile release list")
    for name, namespace, _, _, _ in ordered:
        matches = [r for r in listed if r.get("name") == name and r.get("namespace") == namespace]
        if len(matches) != 1 or str(matches[0].get("enabled", "false")).lower() != "true" or str(matches[0].get("installed", "true")).lower() != "true":
            raise ValueError("Release missing, disabled, or ambiguous in Helmfile: " + namespace + "/" + name)
    if env.get("SELFHOST_SECURITY_GATE") == "true":
        identity = env.get("SELFHOST_SIGNING_IDENTITY", "")
        issuer = env.get("SELFHOST_SIGNING_ISSUER", "")
        if not identity or not issuer or not Path("/dev/shm").is_dir():
            raise ValueError("The delivery gate requires a signing identity, issuer, and private memory-backed storage")
        maximum = env.get("SELFHOST_MAXIMUM") == "true"
        policies = identity_gate.decisions(env.get("SELFHOST_IDENTITY_POLICY", "")) if maximum else {}
        manifests = []
        for name, namespace, _, flags, _ in ordered:
            base = ["helmfile", "-e", environment, "--selector", "name=" + name + ",namespace=" + namespace]
            rendered = command(base + ["template"] + flags, root, env)
            try:
                objects = [item for item in yaml.safe_load_all(rendered) if item is not None]
                if maximum:
                    identity_gate.require_access(namespace + "/" + name, objects, policies)
                manifests.extend(objects)
            except yaml.YAMLError:
                raise ValueError("Rendered manifests could not be parsed") from None
        fd, manifest_path = tempfile.mkstemp(prefix="selfhost-gate-", suffix=".json", dir="/dev/shm")
        try:
            with os.fdopen(fd, "w", encoding="utf-8") as out:
                json.dump(manifests, out)
            gate = root.parent / "scripts" / "security" / "delivery_gate.py"
            command([sys.executable, str(gate), "--manifest", manifest_path, "--source", str(root.parent),
                     "--identity", identity, "--issuer", issuer], root, env)
        finally:
            os.unlink(manifest_path)
    digest = hashlib.sha256(raw).hexdigest()
    state_path = Path(args.state).resolve()
    state_path.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
    lock_fd = os.open(str(state_path) + ".lock", os.O_CREAT | os.O_RDWR | os.O_NOFOLLOW, 0o600)
    try:
        fcntl.flock(lock_fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
    except BlockingIOError:
        os.close(lock_fd)
        raise ValueError("Another deployment is using this resume state")
    completed = []
    if state_path.exists():
        state = json.loads(state_path.read_text(encoding="utf-8"))
        if state.get("digest") != digest:
            raise ValueError("Resume state belongs to another plan")
        completed = state.get("completed", [])
        if completed != [item[2] for item in ordered[:len(completed)]]:
            raise ValueError("Resume state is not a valid prefix")
    for name, namespace, key, flags, value_checks in ordered:
        if env.get("SELFHOST_NAMESPACES_ONLY") == "true" and key != "default/namespaces":
            break
        if key in completed and not args.check:
            continue
        if hashlib.sha256(plan_path.read_bytes()).hexdigest() != digest or hashlib.sha256(lock.read_bytes()).hexdigest() != plan["checksum"]:
            raise ValueError("Plan or lockfile changed during execution")
        verify_catalog()
        for value_path, checksum in value_checks:
            if hashlib.sha256(value_path.read_bytes()).hexdigest() != checksum:
                raise ValueError("Release values changed during execution")
        base = ["helmfile", "-e", environment, "--selector", "name=" + name + ",namespace=" + namespace]
        command(base + ["diff", "--suppress-secrets"] + flags, root, env)
        if not args.check:
            consumer_databases.provision(consumers.get(key, []))
            command(base + ["apply", "--suppress-secrets"] + flags, root, env)
            if key == "service/cert-manager" and "default/namespaces" in keys:
                env["SELFHOST_CERTIFICATES_READY"] = "true"
                namespace_flags = next(r[3] for r in ordered if r[2] == "default/namespaces")
                command(["helmfile", "-e", environment, "--selector", "name=namespaces,namespace=default",
                         "apply", "--suppress-secrets"] + namespace_flags, root, env)
            completed.append(key)
            state_path.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
            fd, tmp = tempfile.mkstemp(dir=state_path.parent, prefix=".plan-")
            try:
                with os.fdopen(fd, "w", encoding="utf-8") as out:
                    json.dump({"digest": digest, "completed": completed}, out)
                os.replace(tmp, state_path)
            finally:
                if os.path.exists(tmp):
                    os.unlink(tmp)
        print(("Checked " if args.check else "Applied ") + key, flush=True)


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, KeyError, TypeError, RuntimeError, yaml.YAMLError) as error:
        print("Plan stopped: " + str(error), file=sys.stderr)
        sys.exit(1)
