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
    middleware = {o.get("metadata", {}).get("name"): o.get("spec", {})
                  for o in objects if o.get("kind") == "Middleware"
                  and o.get("apiVersion") == "traefik.io/v1alpha1"}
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
            name = entry.get("IdentityMiddleware", "")
            chain = middleware.get(name, {}).get("chain", {}).get("middlewares", [])
            expected = [{"name": name[:-9] + "-strip"}, {"name": name[:-9] + "-verify"}] if name.endswith("-identity") else []
            if not expected or chain != expected:
                raise ValueError("The identity middleware chain is missing or altered")
            headers = middleware.get(expected[0]["name"], {}).get("headers", {}).get("customRequestHeaders", {})
            required_headers = {"X-Authentik-Username", "X-Authentik-Groups", "X-Authentik-Email", "X-Authentik-Uid", "X-Forwarded-User", "X-Forwarded-Groups", "Remote-User", "Remote-Groups"}
            if any(headers.get(header) != "" for header in required_headers):
                raise ValueError("Identity headers must be stripped before authentication")
            verify = middleware.get(expected[1]["name"], {}).get("forwardAuth", {})
            if not str(verify.get("address", "")).startswith("https://") or verify.get("trustForwardHeader") is not False:
                raise ValueError("The identity verifier must use HTTPS and distrust forwarded headers")
            for rule in spec["rules"]:
                filters = [item.get("extensionRef", {}) for item in rule.get("filters", [])
                           if item.get("type") == "ExtensionRef"]
                if not any(ref.get("kind") == "Middleware" and ref.get("group") == "traefik.io"
                           and ref.get("name") == entry.get("IdentityMiddleware")
                           and ref.get("name", "").endswith("-identity") for ref in filters):
                    raise ValueError("Every protected route rule must use the reviewed identity chain")
