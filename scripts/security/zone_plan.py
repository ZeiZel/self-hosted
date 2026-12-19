"""Plan one namespace cutover from current and proposed rendered resources."""
import argparse
import json
import re
import sys
from pathlib import Path
import yaml

NAME = re.compile(r"[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?")


def inventory(file, zone):
    resources, hosts, selectors, claims, ports = set(), set(), [], set(), {}
    for item in yaml.safe_load_all(file.read_bytes()):
        if not item:
            continue
        meta = item.get("metadata", {})
        if meta.get("namespace") != zone:
            continue
        name, kind, spec = meta["name"], item["kind"], item.get("spec", {})
        resources.add(kind + "/" + name)
        if kind == "HTTPRoute":
            hosts.update(spec.get("hostnames", []))
        elif kind == "PersistentVolumeClaim":
            claims.add(name)
        elif kind == "StatefulSet":
            claims.update(name + "/" + v["metadata"]["name"] for v in spec.get("volumeClaimTemplates", []))
        elif kind == "Service":
            ports[name] = sorted({str(p.get("targetPort", p["port"])) for p in spec.get("ports", [])})
        elif kind == "NetworkPolicy":
            for direction, key in (("ingress", "from"), ("egress", "to")):
                for rule in spec.get(direction, []):
                    for peer in rule.get(key) or [{}]:
                        namespaces = peer.get("namespaceSelector", {}).get("matchLabels", {})
                        selectors.append({"policy": name, "direction": direction,
                                          "namespace": namespaces.get("kubernetes.io/metadata.name"),
                                          "pods": peer.get("podSelector", {}).get("matchLabels", {}),
                                          "ports": rule.get("ports", [])})
    if not resources:
        raise ValueError("empty namespace")
    return resources, hosts, selectors, claims, ports


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("current", type=Path)
    parser.add_argument("proposed", type=Path)
    parser.add_argument("--source", required=True)
    parser.add_argument("--destination", required=True)
    parser.add_argument("--actor", required=True)
    opts = parser.parse_args()
    src, dst = opts.source, opts.destination
    if not NAME.fullmatch(src) or not NAME.fullmatch(dst) or src == dst:
        raise ValueError("select distinct zones")
    old, previous_hosts, _, pvcs, services = inventory(opts.current, src)
    new, hosts, selectors, target_claims, targets = inventory(opts.proposed, dst)
    problems = []
    if previous_hosts - hosts:
        problems.append("lost gateway names")
    if pvcs - target_claims:
        problems.append("missing destination claims")
    if old - new:
        problems.append("removed resources require review")
    for item in selectors:
        if not all(item[k] for k in ("namespace", "pods", "ports")):
            problems.append("review broad policy " + item["policy"])
    dns = {name + "." + src + ".svc.cluster.local": name + "." + dst + ".svc.cluster.local" if name in targets else None
           for name in services}
    if not selectors:
        problems.append("destination lacks scoped network policy")
    print(json.dumps(dict(actor=opts.actor, scope=[src, dst], decision="blocked" if problems else "review",
                          reasons=sorted(set(problems)), lostRoutes=sorted(previous_hosts - hosts),
                          removed=sorted(old-new), added=sorted(new-old), dns=dns, oldPorts=services,
                          destinationPorts=targets, selectors=selectors, restoreClaims=sorted(pvcs),
                          rollback={"namespace": src, "keepClaims": sorted(pvcs),
                                    "restoreRoutes": sorted(previous_hosts), "retainOriginalRoles": True}), sort_keys=True))
    return 2 if problems else 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (OSError, KeyError, TypeError, ValueError, yaml.YAMLError):
        sys.exit("Unable to inventory both namespace revisions")
