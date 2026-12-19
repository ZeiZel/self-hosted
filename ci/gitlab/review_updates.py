"""Check updated image references using a pinned public key from the review image."""
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import yaml


def images(node):
    if isinstance(node, dict):
        if isinstance(node.get("repository"), str) and node.get("tag"):
            yield node["repository"] + ":" + str(node["tag"])
        for name, value in node.items():
            if name == "image" and isinstance(value, str):
                yield value
            else:
                yield from images(value)
    elif isinstance(node, list):
        for value in node:
            yield from images(value)


def extract(raw):
    return {image for doc in yaml.safe_load_all(raw) for image in images(doc)}


base = os.environ["CI_MERGE_REQUEST_DIFF_BASE_SHA"]
if not re.fullmatch("[0-9a-f]{40,64}", base):
    raise ValueError("Invalid merge base")
updated = set()
for filename in Path(sys.argv[1]).read_text().splitlines():
    path = Path(filename)
    if not filename.startswith(("kubernetes/", "catalog/")) or path.is_symlink() or not path.is_file():
        raise ValueError("Manual review required for changes outside approved package paths")
    previous = subprocess.check_output(["git", "show", base + ":" + filename])
    if path.name == "Chart.yaml":
        before = {d["name"]: d for d in yaml.safe_load(previous).get("dependencies", [])}
        for dep in yaml.safe_load(path.read_bytes()).get("dependencies", []):
            if dep != before.get(dep["name"]):
                if not dep["repository"].startswith("oci://"):
                    raise ValueError("Non-OCI dependencies require manual provenance review")
                updated.add(dep["repository"][6:].rstrip("/") + "/" + dep["name"] + ":" + dep["version"])
    else:
        updated.update(extract(path.read_bytes()) - extract(previous))
if not updated:
    raise ValueError("No verifiable changes found. Manual review required.")
for image in sorted(updated):
    if not re.fullmatch(r"[a-z0-9][a-z0-9.:/_-]+(?:@[a-z0-9:]+|:[a-zA-Z0-9_.-]+)", image) or image.endswith(":latest"):
        raise ValueError("Unpinned or invalid image")
    subprocess.run(["cosign", "verify", "--key", "/etc/selfhost/cosign.pub", image], check=True, stdout=subprocess.DEVNULL)
print(json.dumps({"verified": sorted(updated)}))
