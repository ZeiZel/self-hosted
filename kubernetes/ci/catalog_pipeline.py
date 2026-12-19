#!/usr/bin/env python3
"""Build and publish a reviewed Native chart without exposing credentials."""
import base64
import hashlib
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path

import yaml

NAME = re.compile(r"^[a-z0-9](?:[-a-z0-9]*[a-z0-9])?$")
DIGEST_IMAGE = re.compile(r"^[a-z0-9][a-z0-9._:/-]*@sha256:[a-f0-9]{64}$")
VERSION = re.compile(r"^[0-9]+\.[0-9]+\.[0-9]+(?:[-+][A-Za-z0-9.-]+)?$")
DIGEST = re.compile(r"sha256:[a-f0-9]{64}")


def run(args, env, cwd, stdin=None, capture=False, output=None):
    with open(output, "wb") if output else open(os.devnull, "wb") as stream:
        result = subprocess.run(args, cwd=cwd, env=env, input=stdin, stdout=subprocess.PIPE if capture else stream,
                                stderr=subprocess.PIPE if capture else subprocess.DEVNULL, timeout=600, check=False)
    if result.returncode:
        raise ValueError("Catalog pipeline command failed: " + args[0])
    return (result.stdout + result.stderr).decode("utf-8", "replace") if capture else ""


def copy_safe(source, dest):
    total = 0
    count = 0
    source = source.resolve(strict=True)
    for directory, dirs, files in os.walk(source, followlinks=False):
        dirs.sort()
        files.sort()
        for name in dirs + files:
            path = Path(directory) / name
            if path.is_symlink():
                raise ValueError("Chart tree contains a symbolic link")
            if path.is_file():
                total += path.stat().st_size
                count += 1
                if total > 100 * 1024 * 1024 or count > 10000:
                    raise ValueError("Chart tree exceeds package limits")
            elif not path.is_dir():
                raise ValueError("Chart tree contains a special file")
    shutil.copytree(source, dest)


def load_yaml(path):
    if path.is_symlink() or not path.is_file() or path.stat().st_size > 1024 * 1024:
        raise ValueError("Invalid chart metadata file")
    return yaml.safe_load(path.read_text(encoding="utf-8")) or {}


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def harbor_get(host, path, user, password):
    credentials = base64.b64encode((user + ":" + password).encode()).decode()
    request = urllib.request.Request("https://" + host + path, headers={"Authorization": "Basic " + credentials})
    try:
        opener = urllib.request.build_opener(NoRedirect())
        with opener.open(request, timeout=30) as response:
            if response.status != 200:
                raise ValueError("Unexpected Harbor response")
            return response.read(1024 * 1024 + 1)
    except urllib.error.HTTPError as error:
        if error.code == 404:
            return None
        raise ValueError("Harbor request failed") from None
    except urllib.error.URLError:
        raise ValueError("Harbor request failed") from None


def harbor_missing(host, project, repo, tag, user, password):
    encoded_repo = urllib.parse.quote(urllib.parse.quote(repo, safe=""), safe="")
    path = "/api/v2.0/projects/" + urllib.parse.quote(project, safe="") + "/repositories/" + encoded_repo + "/artifacts/" + urllib.parse.quote(tag, safe="")
    if harbor_get(host, path, user, password) is not None:
        raise ValueError("Target artifact version already exists")


def require_immutable_project(host, project, user, password):
    raw = harbor_get(host, "/api/v2.0/projects/" + urllib.parse.quote(project, safe="") + "/immutabletagrules", user, password)
    if raw is None or len(raw) > 1024 * 1024:
        raise ValueError("Harbor immutability rules are unavailable")
    rules = json.loads(raw)
    if not isinstance(rules, list):
        raise ValueError("Invalid Harbor immutability rules")
    def matches_all(selectors):
        return any(isinstance(item, dict) and item.get("kind") == "doublestar" and item.get("decoration") == "matches" and item.get("pattern") == "**" for item in selectors or [])
    for rule in rules:
        if not isinstance(rule, dict) or rule.get("disabled") is not False:
            continue
        scope = rule.get("scope_selectors") or {}
        if matches_all(rule.get("tag_selectors")) and matches_all(scope.get("repository")):
            return
    raise ValueError("A catch-all immutable-tag rule is required before publication")


def images_from_manifest(path):
    images = set()
    has_network_policy = False
    with path.open(encoding="utf-8") as stream:
        for doc in yaml.safe_load_all(stream):
            if not isinstance(doc, dict):
                continue
            kind = doc.get("kind")
            if kind in ("Secret", "ClusterRole", "ClusterRoleBinding"):
                raise ValueError("Rendered chart contains a prohibited resource")
            if kind == "NetworkPolicy":
                has_network_policy = True
            spec = doc.get("spec") or {}
            if kind in ("Deployment", "StatefulSet", "DaemonSet", "Job"):
                pod = (spec.get("template") or {}).get("spec") or {}
            elif kind == "Pod":
                pod = spec
            else:
                continue
            if any(pod.get(k) is True for k in ("hostNetwork", "hostPID", "hostIPC")):
                raise ValueError("Rendered workload requests host namespaces")
            if any("hostPath" in item for item in (pod.get("volumes") or [])):
                raise ValueError("Rendered workload requests hostPath")
            for container in (pod.get("containers") or []) + (pod.get("initContainers") or []):
                image = container.get("image", "")
                if not DIGEST_IMAGE.fullmatch(image):
                    raise ValueError("Every workload image must be pinned by digest")
                security = container.get("securityContext") or {}
                pod_security = pod.get("securityContext") or {}
                if security.get("privileged") is True or security.get("allowPrivilegeEscalation") is not False:
                    raise ValueError("Container privileges are not restricted")
                if security.get("readOnlyRootFilesystem") is not True or not (security.get("runAsNonRoot") is True or pod_security.get("runAsNonRoot") is True):
                    raise ValueError("Container security context is incomplete")
                resources = container.get("resources") or {}
                if any(not (resources.get(group) or {}).get(key) for group in ("requests", "limits") for key in ("cpu", "memory")):
                    raise ValueError("Container resource requests and limits are required")
                images.add(image)
    if not images or not has_network_policy:
        raise ValueError("Rendered chart requires workloads and NetworkPolicy")
    return sorted(images)


def main():
    action = os.environ.get("SELFHOST_ACTION", "")
    package = os.environ.get("SELFHOST_PACKAGE", "")
    expected = os.environ.get("SELFHOST_EXPECTED_SHA", "")
    commit = os.environ.get("CI_COMMIT_SHA", "")
    image = os.environ.get("CI_JOB_IMAGE", "")
    if action not in ("test", "package", "publish") or not NAME.fullmatch(package):
        raise ValueError("Invalid catalog pipeline action or package")
    if not re.fullmatch(r"[a-f0-9]{40,64}", expected) or commit != expected:
        raise ValueError("Pipeline commit differs from requested revision")
    if not DIGEST_IMAGE.fullmatch(image):
        raise ValueError("CI job image must be pinned by digest")
    if action == "publish" and os.environ.get("CI_COMMIT_REF_PROTECTED") != "true":
        raise ValueError("Publishing requires a protected Git ref")
    root = Path(os.environ["CI_PROJECT_DIR"]).resolve(strict=True)
    src = root / "kubernetes" / "catalog" / package
    if src.is_symlink() or not src.is_dir() or not src.resolve().is_relative_to((root / "kubernetes" / "catalog").resolve()):
        raise ValueError("Package directory is invalid")
    chart = load_yaml(src / "Chart.yaml")
    manifest = load_yaml(src / "selfhost.yaml")
    version = str(chart.get("version", ""))
    base = root / "kubernetes" / "chart-base"
    base_version = str(load_yaml(base / "Chart.yaml").get("version", ""))
    dependencies = chart.get("dependencies") or []
    if chart.get("name") != package or not VERSION.fullmatch(version) or manifest.get("kind") != "Application" or manifest.get("apiVersion") != "selfhost.io/v1alpha1":
        raise ValueError("Package metadata is invalid")
    if (manifest.get("metadata") or {}).get("name") != package or str((manifest.get("metadata") or {}).get("version")) != version:
        raise ValueError("Package descriptor differs from the chart")
    spec = manifest.get("spec") or {}
    if spec.get("level") != "Native" or spec.get("source") != {"type": "local", "path": "."}:
        raise ValueError("Only Native local wrappers can be published by this pipeline")
    if len(dependencies) != 1 or dependencies[0] != {"name": "chart-base", "version": base_version, "repository": "file://../../chart-base"}:
        raise ValueError("Chart must use only the pinned local chart-base")
    if (src / "templates").exists() and any((src / "templates").iterdir()):
        raise ValueError("Native wrapper may not contain custom templates")
    artifacts = root / "selfhost-artifacts"
    artifacts.mkdir(mode=0o700, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix="selfhost-package-") as temp:
        work = Path(temp)
        staged = work / "kubernetes" / "catalog" / package
        staged.parent.mkdir(parents=True)
        copy_safe(src, staged)
        copy_safe(base, work / "kubernetes" / "chart-base")
        env = os.environ.copy()
        env.update({"HOME": str(work), "HELM_CONFIG_HOME": str(work / "helm-config"),
                    "HELM_CACHE_HOME": str(work / "helm-cache"), "HELM_DATA_HOME": str(work / "helm-data"),
                    "HELM_PLUGINS": str(work / "empty-plugins"), "KUBECONFIG": "/dev/null",
                    "DOCKER_CONFIG": str(work / "docker"), "HELM_REGISTRY_CONFIG": str(work / "docker" / "config.json")})
        run(["helm", "dependency", "build", str(staged)], env, work)
        run(["helm", "lint", str(staged)], env, work)
        rendered = work / "rendered.yaml"
        run(["helm", "template", "review", str(staged), "--no-hooks", "--include-crds"], env, work, output=rendered)
        if rendered.stat().st_size > 100 * 1024 * 1024:
            raise ValueError("Rendered manifests exceed size limit")
        images = images_from_manifest(rendered)
        run(["trivy", "fs", "--scanners", "secret", "--exit-code", "1", str(staged)], env, work)
        run(["trivy", "config", "--exit-code", "1", "--severity", "HIGH,CRITICAL", str(rendered)], env, work)
        for workload_image in images:
            run(["trivy", "image", "--exit-code", "1", "--severity", "HIGH,CRITICAL", workload_image], env, work)
        if action == "test":
            print("Catalog tests and scans passed")
            return
        run(["helm", "package", str(staged), "--destination", str(artifacts)], env, work)
        archive = artifacts / (package + "-" + version + ".tgz")
        if not archive.is_file():
            raise ValueError("Packaged chart is missing")
        if action == "package":
            print("Catalog package created")
            return
        destination = urllib.parse.urlsplit(os.environ.get("SELFHOST_DESTINATION", ""))
        if destination.scheme != "oci" or not destination.hostname or destination.username or destination.password or destination.query or destination.fragment:
            raise ValueError("Invalid Harbor OCI destination")
        parts = [part for part in destination.path.split("/") if part]
        if not parts or any(not NAME.fullmatch(part) for part in parts):
            raise ValueError("Invalid Harbor project or repository")
        if destination.netloc != os.environ.get("SELFHOST_HARBOR_HOST", ""):
            raise ValueError("Destination must match the configured Harbor host")
        user = os.environ.get("HARBOR_USER", "")
        password = os.environ.get("HARBOR_PASSWORD", "")
        if not user or not password or not os.environ.get("COSIGN_PRIVATE_KEY") or "COSIGN_PASSWORD" not in os.environ:
            raise ValueError("Protected registry and signing credentials are required")
        project = parts[0]
        require_immutable_project(destination.netloc, project, user, password)
        repo = "/".join(parts[1:] + [package])
        index_repo = "/".join(parts[1:] + ["selfhost-index"])
        index_tag = package + "-" + version
        harbor_missing(destination.netloc, project, repo, version, user, password)
        harbor_missing(destination.netloc, project, index_repo, index_tag, user, password)
        (work / "docker").mkdir(mode=0o700)
        run(["helm", "registry", "login", destination.netloc, "--username", user, "--password-stdin"], env, work, stdin=password.encode())
        signature = artifacts / (archive.name + ".sig")
        run(["cosign", "sign-blob", "--yes", "--key", "env://COSIGN_PRIVATE_KEY", "--output-signature", str(signature), str(archive)], env, work)
        pushed = run(["helm", "push", str(archive), os.environ["SELFHOST_DESTINATION"]], env, work, capture=True)
        matches = DIGEST.findall(pushed)
        if not matches:
            raise ValueError("Harbor did not return an artifact digest")
        digest = matches[-1]
        chart_ref = destination.netloc + "/" + "/".join(parts + [package]) + "@" + digest
        run(["cosign", "sign", "--yes", "--key", "env://COSIGN_PRIVATE_KEY", chart_ref], env, work)
        entry = artifacts / "index.json"
        entry.write_text(json.dumps({"package": package, "version": version, "appVersion": chart.get("appVersion"), "digest": digest, "revision": commit}, sort_keys=True) + "\n", encoding="utf-8")
        index_ref = destination.netloc + "/" + "/".join(parts + ["selfhost-index"]) + ":" + index_tag
        pushed_index = run(["oras", "push", "--artifact-type", "application/vnd.selfhost.catalog.index.v1+json", index_ref, str(entry) + ":application/json"], env, work, capture=True)
        index_digests = DIGEST.findall(pushed_index)
        if not index_digests:
            raise ValueError("Harbor did not return an index digest")
        run(["cosign", "sign", "--yes", "--key", "env://COSIGN_PRIVATE_KEY", index_ref.rsplit(":", 1)[0] + "@" + index_digests[-1]], env, work)
        print("Signed chart and catalog index entry published")


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, KeyError, TypeError, yaml.YAMLError, subprocess.TimeoutExpired):
        print("Catalog pipeline stopped; verify configuration and scan results", file=sys.stderr)
        sys.exit(1)
