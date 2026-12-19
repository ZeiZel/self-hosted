"""Verify a private OCI index or chart without exposing registry credentials."""
import base64
import json
import os
from pathlib import Path
import re
import stat
import subprocess
import sys
from urllib.parse import urlsplit


def main(location, reference, image, pull):
    os.umask(0o077)
    policy = json.loads(Path('/run/source.json').read_text(encoding='utf-8'))
    if (policy['type'], policy['location'], policy['image']) != ('oci', location, image):
        raise ValueError('Source binding mismatch')
    parsed = urlsplit(location)
    if parsed.scheme != 'oci' or not parsed.hostname or parsed.username or parsed.query or parsed.fragment or not parsed.path.endswith('/selfhost-index'):
        raise ValueError('Invalid source')
    registry = parsed.netloc
    index = registry + parsed.path
    base = index.removesuffix('/selfhost-index') + '/'
    match = re.fullmatch(r'(.+)@sha256:[a-f0-9]{64}', reference)
    if not match or (match.group(1) != index and not (match.group(1).startswith(base) and re.fullmatch(r'[a-z0-9][-a-z0-9]*', match.group(1)[len(base):]))):
        raise ValueError('Reference is outside the configured source')
    user, password = policy['username'], policy['password']
    if not user or not password or any(ch.isspace() for ch in user + password):
        raise ValueError('Invalid credentials')
    docker = Path('/tmp/docker')
    docker.mkdir(mode=0o700)
    auth = base64.b64encode((user + ':' + password).encode()).decode()
    (docker / 'config.json').write_text(json.dumps({'auths': {registry: {'auth': auth}}}), encoding='utf-8')
    os.environ.update(HOME='/tmp', DOCKER_CONFIG=str(docker))
    subprocess.run(['cosign', 'verify', '--key', '/trust/key.pub', reference], check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=160)
    if pull == 'true':
        if match.group(1) != index:
            raise ValueError('Only the index may be exported')
        subprocess.run(['oras', 'pull', reference, '--output', '/work'], check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=160)
        entries = list(Path('/work').iterdir())
        if len(entries) != 1 or entries[0].name != 'index.json':
            raise ValueError('Invalid index payload')
        info = entries[0].lstat()
        if not stat.S_ISREG(info.st_mode) or info.st_size > 1048576:
            raise ValueError('Invalid index payload')
        with open('/output/index.json', 'xb') as target:
            target.write(entries[0].read_bytes())


if __name__ == '__main__':
    try:
        main(*sys.argv[1:])
    except Exception:
        raise SystemExit('Private OCI verification failed') from None
