#!/usr/bin/env python3
"""Generate Xray routing rules without embedding tunnel credentials."""
import argparse
import ipaddress
import json
import os
import re
import sys

DOMAIN = re.compile(r"^[A-Za-z0-9][A-Za-z0-9.-]*[A-Za-z0-9]$")


def main():
    p = argparse.ArgumentParser()
    p.add_argument("source", help="JSON routing settings")
    p.add_argument("destination", help="New routing JSON file")
    args = p.parse_args()
    with open(args.source, encoding="utf-8-sig") as f:
        settings = json.load(f)
    profile = settings["profile"]
    if profile not in {"direct", "vpn", "selective", "internal", "blocked"}:
        raise ValueError("Invalid routing profile")
    networks = settings.get("internalCidrs", [])
    if not isinstance(networks, list) or not networks:
        raise ValueError("Explicit internal CIDRs are required")
    networks = [str(ipaddress.ip_network(cidr, strict=False)) for cidr in networks]
    bypass = settings.get("internalDomains", [])
    selected = settings.get("vpnDomains", [])
    for domains in (bypass, selected):
        if not isinstance(domains, list) or any(not isinstance(d, str) or not DOMAIN.fullmatch(d) for d in domains):
            raise ValueError("Invalid domain list")
    if profile == "selective" and not selected:
        raise ValueError("Selective profile requires VPN domains")
    rules = []
    if profile != "blocked":
        rules.append({"type": "field", "ip": networks, "outboundTag": "direct"})
    if bypass and profile != "blocked":
        rules.append({"type": "field", "domain": ["domain:" + d for d in bypass], "outboundTag": "direct"})
    if profile == "selective":
        rules.append({"type": "field", "domain": ["domain:" + d for d in selected], "outboundTag": "vpn"})
    final = {"direct": "direct", "vpn": "vpn", "selective": "direct", "internal": "blocked", "blocked": "blocked"}[profile]
    rules.append({"type": "field", "network": "tcp,udp", "outboundTag": final})
    fd = os.open(args.destination, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600)
    with os.fdopen(fd, "w", encoding="utf-8") as f:
        json.dump({"domainStrategy": "IPIfNonMatch", "rules": rules}, f, indent=2)
        f.write("\n")
    print("Wrote routing rules for " + profile)


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, TypeError, KeyError) as error:
        print("Routing configuration rejected: " + str(error), file=sys.stderr)
        sys.exit(1)
