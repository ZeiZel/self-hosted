#!/usr/bin/env python3
"""Read a scoped directory into a private, versioned Selfhost snapshot."""
import argparse
import json
import os
import re
import ssl
import tempfile
from datetime import datetime, timezone
from pathlib import Path

from ldap3 import Connection, Server, Tls, SUBTREE


def collect(config):
    mode = config["transport"]
    if mode not in ("ldaps", "starttls"):
        raise ValueError("Verified LDAP transport is required")
    source = config["source"]
    if not re.fullmatch(r"[a-z0-9][a-z0-9-]{0,62}", source):
        raise ValueError("Invalid directory source")
    tls = Tls(validate=ssl.CERT_REQUIRED, ca_certs_file=config["caFile"],
              valid_names=[config["host"]])
    server = Server(config["host"], tls=tls, use_ssl=mode == "ldaps",
                    port=config.get("port", 636 if mode == "ldaps" else 389),
                    connect_timeout=10)
    password = Path(config["bindPasswordFile"]).read_text().rstrip("\r\n")
    if not password or not config["bindDN"] or not config["baseDN"]:
        raise ValueError("Anonymous binds and empty search bases are disabled")
    conn = Connection(server, user=config["bindDN"], password=password,
                      auto_referrals=False, receive_timeout=30, raise_exceptions=True)
    by_dn, records, groups = {}, [], {}
    attr = config.get("idAttribute", "objectGUID")
    try:
        conn.open()
        if mode == "starttls" and not conn.start_tls():
            raise RuntimeError("StartTLS unavailable")
        if not conn.bind():
            raise RuntimeError("Directory authentication failed")
        for kind, query in (("user", config["userFilter"]), ("group", config["groupFilter"])):
            attrs = [attr, "mail", "displayName", "department"]
            if kind == "group":
                attrs.append("member")
            entries = conn.extend.standard.paged_search(
                config["baseDN"], query, SUBTREE, attributes=attrs,
                paged_size=500, generator=True)
            for entry in entries:
                if entry["type"] != "searchResEntry":
                    raise RuntimeError("Incomplete LDAP search or referral")
                raw = entry["raw_attributes"]
                if any(key.lower().startswith("member;range") for key in raw):
                    raise RuntimeError("Incomplete group membership range")
                if len(raw.get(attr, [])) != 1 or not raw[attr][0]:
                    raise RuntimeError("Stable directory identifier required")
                identifier = source + "/" + raw[attr][0].hex()
                dn = entry["dn"].casefold()
                if dn in by_dn or identifier in by_dn.values():
                    raise RuntimeError("Ambiguous directory identity")
                by_dn[dn] = identifier
                item = {"id": identifier, "source": source, "kind": kind}
                for key in ("mail", "displayName", "department"):
                    if raw.get(key):
                        item[key] = raw[key][0].decode("utf-8")
                records.append(item)
                if kind == "group":
                    groups[identifier] = [v.decode().casefold() for v in raw.get("member", [])]
            if conn.result and conn.result.get("result") != 0:
                raise RuntimeError("Incomplete directory result")
    finally:
        conn.unbind()
    if not records:
        raise RuntimeError("Refusing to erase directory from an empty search")
    edges = [{"member": by_dn[dn], "group": group, "source": source}
             for group, members in groups.items() for dn in members if dn in by_dn]
    return {"source": source, "capturedAt": datetime.now(timezone.utc).isoformat(),
            "identities": records, "memberships": edges, "readOnly": True}


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("config", type=Path)
    parser.add_argument("--probe", action="store_true")
    args = parser.parse_args()
    config = json.loads(args.config.read_text())
    snapshot = collect(config)
    if args.probe:
        print("Directory connection succeeded")
        return
    path = Path(config["snapshot"])
    path.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
    fd, temp = tempfile.mkstemp(dir=path.parent)
    try:
        with os.fdopen(fd, "w") as out:
            json.dump(snapshot, out)
            out.flush()
            os.fsync(out.fileno())
        os.replace(temp, path)
    finally:
        Path(temp).unlink(missing_ok=True)


if __name__ == "__main__":
    try:
        main()
    except Exception as exc:
        raise SystemExit("Directory read failed, retained previous snapshot (" +
                         type(exc).__name__ + ")") from None
