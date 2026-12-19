"""Run in the operator-approved fetch image with one read-only Vault Agent mount."""
import base64
import json
import hashlib
import os
from pathlib import Path
import re
import subprocess
import sys
import urllib.parse
import urllib.request


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args):
        return None


def main(kind, url, version, chart, image, policy_url):
    os.umask(0o077)
    policy = json.loads(Path("/run/source.json").read_text())
    if (kind, policy_url, image) != (policy["type"], policy["location"], policy["image"]):
        raise ValueError("Source binding mismatch")
    if url != policy_url:
        prefix = policy_url.removesuffix('/selfhost-index') + '/'
        if kind != 'oci' or not policy_url.endswith('/selfhost-index') or not url.startswith(prefix) or not re.fullmatch('[a-z0-9][-a-z0-9]*', url[len(prefix):]):
            raise ValueError("Chart is outside the configured index repository")
    user, password = policy["username"], policy["password"]
    parsed = urllib.parse.urlsplit(url)
    if not user or not password or any(ch.isspace() for ch in user + password):
        raise ValueError("Invalid source credentials")
    if parsed.scheme != ("oci" if kind == "oci" else "https") or not parsed.hostname or parsed.username or parsed.query or parsed.fragment:
        raise ValueError("Invalid source")
    os.environ.update(HOME="/tmp", GIT_TERMINAL_PROMPT="0", GIT_CONFIG_GLOBAL="/dev/null",
                      GIT_CONFIG_SYSTEM="/dev/null", GIT_LFS_SKIP_SMUDGE="1", HELM_PLUGINS="/tmp/no-plugins")
    auth = base64.b64encode((user + ":" + password).encode()).decode()
    if kind == "git":
        if not re.fullmatch("[a-f0-9]{40}", version):
            raise ValueError("Commit required")
        Path("/tmp/.netrc").write_text(f"machine {parsed.hostname} login {user} password {password}\n")
        args = ["git", "-c", "core.hooksPath=/dev/null", "-c", "protocol.file.allow=never", "-c", "http.followRedirects=false"]
        subprocess.run(args + ["clone", "--no-checkout", "--", url, "/work/repository"], check=True)
        subprocess.run(args + ["-C", "/work/repository", "checkout", "--detach", version], check=True)
    elif kind == "oci":
        if not re.fullmatch("sha256:[a-f0-9]{64}", version):
            raise ValueError("Digest required")
        path = Path("/tmp/registry.json")
        path.write_text(json.dumps({"auths": {parsed.netloc: {"auth": auth}}}))
        subprocess.run(["helm", "pull", "--registry-config", str(path), url + "@" + version,
                        "--destination", "/work"], check=True)
    elif kind == "helm":
        import yaml
        opener = urllib.request.build_opener(NoRedirect, urllib.request.ProxyHandler({}))
        def fetch(address, limit):
            u = urllib.parse.urlsplit(address)
            if u.scheme != "https" or u.netloc != parsed.netloc or u.username or u.fragment:
                raise ValueError("Cross-origin chart download")
            request = urllib.request.Request(address, headers={"Authorization": "Basic " + auth})
            with opener.open(request, timeout=30) as f:
                data = f.read(limit + 1)
            if len(data) > limit:
                raise ValueError("Chart exceeds limit")
            return data
        index = yaml.safe_load(fetch(url.rstrip("/") + "/index.yaml", 8 << 20))
        matches = [item for item in index["entries"][chart] if item["version"] == version]
        if len(matches) != 1:
            raise ValueError("No unique version")
        item = matches[0]
        address = urllib.parse.urljoin(url.rstrip("/") + "/", item["urls"][0])
        body = fetch(address, 80 << 20)
        if hashlib.sha256(body).hexdigest() != item["digest"]:
            raise ValueError("Helm package digest mismatch")
        Path("/work/chart.tgz").write_bytes(body)
    else:
        raise ValueError("Unknown source")


if __name__ == "__main__":
    try:
        main(*sys.argv[1:])
    except Exception:
        raise SystemExit("Private source fetch failed") from None
