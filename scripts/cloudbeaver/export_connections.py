#!/usr/bin/env python3
"""Export connection metadata without credentials for manual CloudBeaver import."""
import argparse
import ipaddress
import json
import os
import re
import sys

DRIVERS = {"postgresql", "mysql", "mariadb", "sqlite", "sqlserver", "oracle"}
HOST = re.compile(r"^[A-Za-z0-9.-]+$")


def clean(record):
    if not isinstance(record, dict):
        raise ValueError("Every connection must be an object")
    name = record.get("name")
    driver = record.get("driver", "").lower()
    host = record.get("host", "")
    database = record.get("database", "")
    port = record.get("port")
    if not isinstance(name, str) or not name.strip() or len(name) > 200:
        raise ValueError("Every connection requires a name")
    if driver not in DRIVERS:
        raise ValueError("Unsupported driver for connection " + name)
    if driver != "sqlite":
        try:
            ipaddress.ip_address(host)
        except ValueError:
            if not isinstance(host, str) or not HOST.fullmatch(host):
                raise ValueError("Invalid host for connection " + name)
        if not isinstance(port, int) or isinstance(port, bool) or not 1 <= port <= 65535:
            raise ValueError("Invalid port for connection " + name)
    if not isinstance(database, str) or len(database) > 255:
        raise ValueError("Invalid database for connection " + name)
    return {"name": name, "driver": driver, "host": host, "port": port, "database": database}


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("source", help="JSON array of exported connection metadata")
    parser.add_argument("destination", help="New JSON file (existing files are never overwritten)")
    args = parser.parse_args()
    with open(args.source, encoding="utf-8-sig") as source:
        records = json.load(source)
    if not isinstance(records, list):
        raise ValueError("Expected an array of connections")
    sanitized = [clean(record) for record in records]
    names = [entry["name"] for entry in sanitized]
    if len(set(names)) != len(names):
        raise ValueError("Connection names must be unique")
    fd = os.open(args.destination, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600)
    with os.fdopen(fd, "w", encoding="utf-8") as output:
        json.dump({"connections": sanitized}, output, indent=2)
        output.write("\n")
    print("Exported %d connection definitions without credentials" % len(sanitized))


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, TypeError) as error:
        print("Export stopped: " + str(error), file=sys.stderr)
        sys.exit(1)
