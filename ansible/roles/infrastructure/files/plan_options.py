"""Read the approved wizard selections without delegating arbitrary Ansible variables."""
import hashlib
import json
from pathlib import Path
import re
import subprocess
import sys

GROUPS = {
    "network": ("xray_proxy_enabled", "xray_proxy_values_file", "xray_proxy_profile_file",
                "xray_proxy_routes_reviewed", "istio_enabled", "istio_chart_version",
                "istio_cni_values_file"),
    "telemetry": ("observability_enabled", "elastic_logging_enabled", "elastic_logging_mode",
                  "elastic_logging_values_file"),
    "security": ("security_profile_enabled", "security_profile", "security_gate_enabled",
                 "security_admission_enabled", "security_policy_mode"),
    "backup": ("velero_schedule_enabled", "velero_schedule_name", "velero_schedule_location",
               "velero_schedule_namespace", "velero_schedule_cluster_resources", "velero_schedule_cron", "velero_schedule_ttl", "velero_schedule_namespaces"),
    "updates": ("scheduled_plan_enabled", "scheduled_plan_config"),
}


def key(name):
    return name.replace("_", "").lower()


def project(options):
    if not isinstance(options, dict) or set(options) - GROUPS.keys():
        raise ValueError("unsupported deployment section")
    result = {}
    for section, settings in options.items():
        fields = {key(n): n for n in GROUPS[section]}
        for raw, value in settings.items():
            if section == "telemetry" and raw == "components":
                env = {}
                supported = {"prometheus", "prometheus_operator", "alertmanager", "grafana", "loki", "alloy", "pyroscope", "tempo"}
                for component in supported:
                    spec = value.get(component, {})
                    prefix = "SELFHOST_" + component.upper()
                    env[prefix + "_ENABLED"] = "false"
                    if spec.get("enabled") is not True:
                        continue
                    file = spec["valuesFile"]
                    if not re.fullmatch(r"/[A-Za-z0-9._/-]+", file) or ".." in Path(file).parts:
                        raise ValueError("invalid telemetry path")
                    if not re.fullmatch(r"[0-9]+[.][0-9]+[.][0-9]+", spec["version"]):
                        raise ValueError("invalid telemetry chart version")
                    env[prefix + "_ENABLED"] = "true"
                    env[prefix + "_VALUES"] = file
                    env[prefix + "_VERSION"] = spec["version"]
                if set(value) - supported:
                    raise ValueError("unsupported telemetry selection")
                result["selfhost_observability_choices"] = env
                continue
            name = fields[key(raw)]
            if name in result:
                raise ValueError("duplicate setting")
            if name.endswith(("_enabled", "_reviewed", "_cluster_resources")):
                if type(value) is not bool:
                    raise ValueError("invalid flag")
                # An unset opt-in may not undo mandatory controls in inventory.
                if not value and section == "security":
                    continue
            elif name == "velero_schedule_namespaces":
                if value is None:
                    continue
                if not isinstance(value, list) or not all(n == "*" or re.fullmatch(r"[a-z0-9][a-z0-9-]{0,62}", n) for n in value):
                    raise ValueError("invalid backup scope")
            elif not isinstance(value, str) or not re.fullmatch(r"[A-Za-z0-9_.,*/ -]{0,1024}", value):
                raise ValueError("invalid configuration value")
            elif name.endswith(("_file", "_config")) and value:
                if not value.startswith("/") or ".." in Path(value).parts or " " in value:
                    raise ValueError("expected absolute controller path")
            if value != "":
                result[name] = value
    return result


def installation(locked):
    if not locked.get("freshInstallation"):
        return {}
    if locked["freshInstallation"] is not True:
        raise ValueError("invalid installation mode")
    items = locked["packages"]
    bindings = locked.get("initialBindings", {})
    modes = {}
    consumers = []
    requires = set()
    for item in items:
        if item["package"] in {"vault", "consul", "minio", "valkey", "hub", "teamcity", "youtrack", "bytebase"}:
            raise ValueError("retained package in new installation")
        for provider in item.get("platform", []):
            requires.add(provider)
            if provider == "openbao":
                continue
            allowed = {"redis": {"standalone", "sentinel", "cluster", "external"},
                       "seaweedfs": {"single", "distributed", "ha", "external"}}
            client = bindings[item["id"]][provider]
            mode = client["mode"]
            if mode not in allowed[provider] or modes.setdefault(provider, mode) != mode or client["tls"] is not True:
                raise ValueError("inconsistent new-install binding")
            if provider == "redis":
                if client["usage"] not in {"cache", "durable"} or (item["package"] == "gitlab" and mode == "cluster"):
                    raise ValueError("invalid Redis consumer")
                consumers.append({"name": item["id"], "workload_class": client["usage"]})
    if requires and items[0]["id"] != "default/namespaces":
        raise ValueError("managed providers require the namespaces release first")
    result = {"selfhost_fresh_installation": True, "selfhost_plan_providers": sorted(requires),
              "redis_provider_enabled": "redis" in requires, "s3_provider_enabled": "seaweedfs" in requires}
    if consumers:
        result.update(redis_provider_mode=modes["redis"], redis_provider_consumers=consumers)
        if modes["redis"] != "external":
            if len({c["workload_class"] for c in consumers}) != 1:
                raise ValueError("incompatible workload classes")
            result["redis_provider_workload_class"] = consumers[0]["workload_class"]
    if "seaweedfs" in modes:
        result["s3_provider_mode"] = modes["seaweedfs"]
    return result


def read_plan(root, path, digest, kubeconfig):
    raw = Path(path).read_bytes()
    if hashlib.sha256(raw).hexdigest() != digest:
        raise ValueError("unapproved plan")
    plan = json.loads(raw)
    lock = (root / plan["lockfile"]).resolve(strict=True)
    if not lock.is_relative_to(root):
        raise ValueError("invalid lock location")
    content = lock.read_bytes()
    if hashlib.sha256(content).hexdigest() != plan["checksum"]:
        raise ValueError("lock changed")
    locked = json.loads(content)
    for field in ("environment", "context", "revision", "releases", "options"):
        if plan.get(field) != locked.get(field):
            raise ValueError("plan changed")
    if subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=root, text=True).strip() != plan["revision"]:
        raise ValueError("stale revision")
    current = subprocess.check_output(["kubectl", "--kubeconfig", kubeconfig, "config", "current-context"], text=True).strip()
    if current != plan["context"]:
        raise ValueError("stale context")
    options = project(plan.get("options", {}))
    options.update(installation(locked))
    options["selfhost_plan_household"] = sorted({item["package"] for item in locked["packages"]
                                                  if item["package"] in {"sure", "sparkyfitness"}})
    options["selfhost_plan_routes"] = any(r.get("name") == "traefik" and r.get("namespace") == "ingress" for r in plan["releases"])
    return options


if __name__ == "__main__":
    try:
        print(json.dumps(read_plan(Path(sys.argv[1]).resolve(), *sys.argv[2:])))
    except (OSError, ValueError, TypeError, KeyError, AttributeError, subprocess.SubprocessError):
        sys.exit("Cannot use the deployment plan, context or wizard settings")
