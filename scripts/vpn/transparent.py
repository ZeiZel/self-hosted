"""Configure a dedicated, already routed Linux egress segment. No host default route changes."""
import ipaddress
import json
from pathlib import Path
import re
import subprocess
import sys
import os

ROOT = Path("/etc/selfhost-egress")
RUNTIME = Path("/run/selfhost-egress")


def command(*args, stdin=None):
    return subprocess.run(args, input=stdin, text=True, capture_output=True, check=True).stdout


def load():
    profile = json.loads((ROOT / "profile.json").read_text())
    interface = profile["interface"]
    if not re.fullmatch(r"[a-zA-Z0-9][a-zA-Z0-9_.-]{0,14}", interface) or interface == "lo":
        raise ValueError("Invalid dedicated downstream interface")
    if profile["profile"] not in ("vpn", "selective") or profile["scope"] not in ("selected", "global"):
        raise ValueError("Invalid gateway scope")
    if not profile["recoveryConfirmed"] or not profile["noAlternativeUplink"]:
        raise ValueError("Independent management access and isolated downstream routing required")
    if profile["scope"] == "global" and profile.get("confirmation") != "ROUTE ALL EXTERNAL TRAFFIC":
        raise ValueError("Global routing was not approved")
    if profile["profile"] == "selective" and not profile.get("vpnDomains"):
        raise ValueError("Selective routing requires explicit domains")
    for d in profile.get("vpnDomains", []):
        if not re.fullmatch("[a-zA-Z0-9.-]+", d):
            raise ValueError("Invalid domain")
    return profile


def rules(profile):
    device = profile["interface"]
    blocks = {"clients": profile["sourceCidrs"], "internal": profile["internalCidrs"]}
    for group in ("podCidrs", "serviceCidrs", "lanCidrs", "controlCidrs", "dnsCidrs"):
        if not profile[group]:
            raise ValueError("Missing internal network selection")
        blocks["internal"] += profile[group]
    if not blocks["clients"]:
        raise ValueError("Empty source selection")
    tunnel = ipaddress.ip_address(profile["tunnelAddress"])
    ingress = [f'iifname != "{device}" return']
    forwarding = [f'iifname != "{device}" return']
    for version, family in ((4, "ip"), (6, "ip6")):
        selected = {}
        for name, entries in blocks.items():
            networks = [ipaddress.ip_network(cidr) for cidr in entries]
            if any(not net.prefixlen for net in networks):
                raise ValueError("Unbounded source or internal CIDR")
            selected[name] = ", ".join(sorted({str(n) for n in networks if n.version == version}))
        if not selected["clients"]:
            continue
        client = family + " saddr { " + selected["clients"] + " } "
        if tunnel.version == version:
            ingress.append(client + family + " daddr " + str(tunnel) + " drop")
        if selected["internal"]:
            allowed = client + family + " daddr { " + selected["internal"] + " } return"
            ingress.append(allowed)
            forwarding.append(allowed)
        ingress.append(client + "meta l4proto { tcp, udp } meta mark set 0x5e17 tproxy to :12345 accept")
    # Failure to intercept must never silently become ordinary IP forwarding.
    ingress.append("drop")
    forwarding.append("drop")
    table = "inet selfhost_egress"
    config = [f"add table {table}", f"flush table {table}"]
    for name, hook, priority, lines in (
        ("intercept", "prerouting", -150, ingress),
        ("guard", "forward", -100, forwarding),
        ("access", "input", -100, ['meta mark != 0x5e17 meta l4proto { tcp, udp } th dport 12345 drop']),
    ):
        config.append(f"add chain {table} {name} {{ type filter hook {hook} priority {priority}; policy accept; }}")
        config.extend(f"add rule {table} {name} {line}" for line in lines)
    return "\n".join(config) + "\n"


def install(profile):
    command("nft", "-f", "-", stdin=rules(profile))
    for family, destination in (("-4", "0.0.0.0/0"), ("-6", "::/0")):
        existing = json.loads(command("ip", family, "-j", "rule", "show"))
        matching = [r for r in existing if r.get("priority") == 10517]
        if matching and (len(matching) != 1 or str(matching[0].get("table")) != "20517" or
                         str(matching[0].get("fwmark")) not in ("0x5e17", "24087")):
            raise ValueError("Routing priority already in use")
        if not matching:
            command("ip", family, "rule", "add", "priority", "10517", "fwmark", "0x5e17", "lookup", "20517")
        command("ip", family, "route", "replace", "local", destination, "dev", "lo", "table", "20517")


def configure(profile):
    # Vault Agent renders a single VLESS outbound into a private tmpfs file.
    location = Path("/run/vault-agent/selfhost-egress.json")
    if location.is_symlink() or location.stat().st_mode & 0o077:
        raise ValueError("Private Vault Agent output required")
    data = json.loads(location.read_text())
    outbound = data["settings"]
    peers = outbound["vnext"]
    if len(peers) != 1 or peers[0]["address"] != profile["tunnelAddress"] or peers[0]["port"] != profile["tunnelPort"]:
        raise ValueError("Outbound peer differs from the reviewed endpoint")
    stream = data["streamSettings"]
    if stream.get("security") not in ("tls", "reality") or stream.get("tlsSettings", {}).get("allowInsecure"):
        raise ValueError("An authenticated transport is required")
    routing = []
    if profile["profile"] == "selective":
        routing.append({"type": "field", "domain": ["domain:" + d for d in profile["vpnDomains"]], "outboundTag": "vpn"})
    routing.append({"type": "field", "network": "tcp,udp", "outboundTag": "vpn" if profile["profile"] == "vpn" else "direct"})
    cfg = {"log": {"loglevel": "warning", "access": "none"},
           "inbounds": [{"listen": "::", "port": 12345, "protocol": "dokodemo-door",
                         "settings": {"network": "tcp,udp", "followRedirect": True},
                         "sniffing": {"enabled": True, "destOverride": ["http", "tls", "quic"], "routeOnly": True},
                         "streamSettings": {"sockopt": {"tproxy": "tproxy"}}}],
           "routing": {"domainStrategy": "AsIs", "rules": routing},
           "outbounds": [{"tag": "blocked", "protocol": "blackhole"},
                         {"tag": "vpn", "protocol": "vless", "settings": outbound, "streamSettings": stream},
                         {"tag": "direct", "protocol": "freedom"}]}
    os.umask(0o077)
    temp = RUNTIME / "next.json"
    temp.write_text(json.dumps(cfg))
    temp.replace(RUNTIME / "config.json")


if __name__ == "__main__":
    try:
        {"install": install, "configure": configure}[sys.argv[1]](load())
    except Exception:
        raise SystemExit("Gateway operation failed. Keep the protected segment isolated.") from None
