"""Match rendered public routes to reviewed sign-in contracts in maximum mode."""
import json
from pathlib import Path
import subprocess


def decisions(path):
    if not Path(path).is_absolute():
        raise ValueError("Set the controller identity policy file for maximum security")
    proc = subprocess.run(["selfhost", "identity-policy", path], capture_output=True, check=False)
    if proc.returncode:
        raise ValueError("Identity provider review is unavailable")
    policies = {}
    for result in json.loads(proc.stdout):
        integration = result["integration"]
        key = integration["Application"], integration["Route"]
        if key in policies or not result["allowed"]:
            raise ValueError("Duplicate or denied application sign-in policy")
        policies[key] = integration
    return policies


def require_access(release, objects, policies):
    for obj in objects:
        spec = obj.get("spec") or {}
        kind = obj.get("kind")
        if kind == "Service" and (spec.get("type") in ("LoadBalancer", "NodePort") or spec.get("externalIPs")):
            if release != "ingress/traefik":
                raise ValueError("Direct service exposure is prohibited")
        if kind in {"Ingress", "IngressRoute", "IngressRouteTCP", "IngressRouteUDP", "TLSRoute", "TCPRoute", "UDPRoute", "GRPCRoute"}:
            raise ValueError("Use reviewed HTTPRoutes or a separately approved protocol gateway")
        if kind != "HTTPRoute":
            continue
        if not spec.get("hostnames") or not spec.get("rules"):
            raise ValueError("Every route requires explicit hosts and rules")
        for host in spec["hostnames"]:
            entry = policies.get((release, host))
            if not entry or "*" in host:
                raise ValueError("The route has no exact sign-in contract")
            if entry["Method"] in {"oidc", "saml", "ldap"} and entry["NativeSSO"] and not entry["SecondarySignIn"]:
                continue
            for rule in spec["rules"]:
                filters = [item.get("extensionRef", {}) for item in rule.get("filters", [])
                           if item.get("type") == "ExtensionRef"]
                if not any(ref.get("kind") == "Middleware" and ref.get("group") == "traefik.io"
                           and ref.get("name") == entry.get("IdentityMiddleware")
                           and ref.get("name", "").endswith("-identity") for ref in filters):
                    raise ValueError("Every protected route rule must use the reviewed identity chain")
