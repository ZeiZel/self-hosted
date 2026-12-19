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
                "istio_cni_values_file", "istio_cni_compatibility_reviewed"),
    "telemetry": ("observability_enabled", "elastic_logging_enabled", "elastic_logging_mode",
                  "elastic_logging_values_file", "elastic_logging_hybrid_routes_reviewed"),
    "security": ("security_profile_enabled", "security_profile", "security_gate_enabled",
                 "security_admission_enabled", "security_policy_mode", "security_audit_reviewed"),
    "backup": ("velero_schedule_enabled", "velero_schedule_name", "velero_schedule_location",
               "velero_schedule_cron", "velero_schedule_ttl", "velero_schedule_namespaces"),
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
            name = fields[key(raw)]
            if name in result:
                raise ValueError("duplicate setting")
            if name.endswith(("_enabled", "_reviewed")):
                if type(value) is not bool:
                    raise ValueError("invalid flag")
                # An unset opt-in may not undo mandatory controls in inventory.
                if not value and section == "security":
                    continue
            elif name == "velero_schedule_namespaces":
                if value is None:
                    continue
                if not isinstance(value, list) or not all(re.fullmatch(r"[a-z0-9][a-z0-9-]{0,62}", n) for n in value):
                    raise ValueError("invalid backup scope")
            elif not isinstance(value, str) or not re.fullmatch(r"[A-Za-z0-9_.,*/ -]{0,1024}", value):
                raise ValueError("invalid configuration value")
            elif name.endswith(("_file", "_config")) and value:
                if not value.startswith("/") or ".." in Path(value).parts or " " in value:
                    raise ValueError("expected absolute controller path")
            if value != "":
                result[name] = value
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
    return project(plan.get("options", {}))


if __name__ == "__main__":
    try:
        print(json.dumps(read_plan(Path(sys.argv[1]).resolve(), *sys.argv[2:])))
    except (OSError, ValueError, TypeError, KeyError, AttributeError, subprocess.SubprocessError):
        sys.exit("Cannot use the deployment plan, context or wizard settings")
