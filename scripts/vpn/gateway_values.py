#!/usr/bin/env python3
"""Build a gateway overlay while keeping the VLESS outbound inside Vault."""
import argparse
import ipaddress
import json
import re
from pathlib import Path

import yaml


def build(chart, source, routes):
    base = yaml.safe_load(chart.read_text())["chart-base"]
    mode = source["profile"]
    if mode not in {"vpn", "selective"}:
        raise ValueError("A gateway requires vpn or selective mode")
    ref = source["secretRef"]
    if not re.fullmatch(r"secret/data/egress/[a-z0-9-]+", ref):
        raise ValueError("Use a dedicated Vault egress path")
    address = ipaddress.ip_address(source["tunnelAddress"])
    port = source["tunnelPort"]
    if not isinstance(port, int) or not 1 <= port <= 65535:
        raise ValueError("Invalid tunnel port")
    workload = base["workloads"][0]
    workload["podLabels"] = {"selfhost.io/egress-mode": mode}
    annotations = workload["podAnnotations"]
    annotations["vault.hashicorp.com/agent-inject-secret-config.json"] = ref
    config = {
        "log": {"loglevel": "warning", "access": "none"},
        "inbounds": [
            {"port": 1080, "protocol": "socks", "settings": {"auth": "noauth", "udp": False}},
            {"port": 8080, "protocol": "http", "settings": {}},
        ],
        "routing": routes,
        "outbounds": [
            {"tag": "blocked", "protocol": "blackhole"},
            {"tag": "vpn", "protocol": "vless", "settings": "__VLESS__", "streamSettings": "__STREAM__"},
            {"tag": "direct", "protocol": "freedom"},
        ],
    }
    encoded = json.dumps(config).replace('"__VLESS__"', '{{ .Data.data.settings | toJSON }}')
    encoded = encoded.replace('"__STREAM__"', '{{ .Data.data.streamSettings | toJSON }}')
    annotations["vault.hashicorp.com/agent-inject-template-config.json"] = (
        '{{ with secret "' + ref + '" }}' + encoded + '{{ end }}')
    network = base["networkPolicy"]
    clients = source["clients"]
    if not clients:
        raise ValueError("At least one explicit client is required")
    for item in clients:
        namespace, name = item.split("/")
        if not all(re.fullmatch(r"[a-z0-9][a-z0-9-]{0,62}", v) for v in (namespace, name)):
            raise ValueError("Invalid client identity")
        network["extraIngress"].append({
            "from": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": namespace}},
                      "podSelector": {"matchLabels": {"app.kubernetes.io/instance": name}}}],
            "ports": [{"protocol": "TCP", "port": n} for n in (1080, 8080)]
        })
    network["extraEgress"].append({
        "to": [{"ipBlock": {"cidr": f"{address}/{address.max_prefixlen}"}}],
        "ports": [{"protocol": "TCP", "port": port}]
    })
    if mode == "selective":
        for raw in source.get("directCidrs", []):
            cidr = ipaddress.ip_network(raw)
            if not cidr.is_global or cidr.prefixlen == 0:
                raise ValueError("Allow only explicit public direct destinations")
            network["extraEgress"].append({"to": [{"ipBlock": {"cidr": str(cidr)}}]})
    return {"chart-base": base}


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("chart", type=Path)
    parser.add_argument("profile", type=Path)
    parser.add_argument("routes", type=Path)
    parser.add_argument("output", type=Path)
    args = parser.parse_args()
    values = build(args.chart, json.loads(args.profile.read_text()), json.loads(args.routes.read_text()))
    with args.output.open("x") as out:
        json.dump(values, out)
