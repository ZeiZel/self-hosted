#!/usr/bin/env python3
"""Create missing PostgreSQL application roles and databases over local TLS."""
import argparse
import json
import os
import re
import stat
import subprocess
import sys

NAME = re.compile(r"^[a-z][a-z0-9_]{0,62}$")


def secure_file(path):
    fd = os.open(path, os.O_RDONLY | os.O_NOFOLLOW)
    info = os.fstat(fd)
    if not stat.S_ISREG(info.st_mode) or info.st_uid != os.geteuid() or info.st_mode & 0o077:
        os.close(fd)
        raise ValueError("Credential files must be owned by the current user and mode 0600 or stricter")
    return fd


def main():
    p = argparse.ArgumentParser()
    p.add_argument("--credentials", required=True)
    p.add_argument("--passfile", required=True)
    p.add_argument("--ca", required=True)
    p.add_argument("--admin", required=True)
    p.add_argument("--host", choices=["localhost", "127.0.0.1"], default="localhost")
    p.add_argument("--port", type=int, default=5432)
    p.add_argument("--check", action="store_true")
    args = p.parse_args()
    if not NAME.fullmatch(args.admin) or not 1 <= args.port <= 65535:
        raise ValueError("Invalid administrator or port")
    with os.fdopen(secure_file(args.credentials), encoding="utf-8-sig") as f:
        items = json.load(f)
    fd = secure_file(args.passfile)
    os.close(fd)
    if not isinstance(items, list) or not items:
        raise ValueError("Credential file must contain application entries")
    names = set()
    for item in items:
        if not isinstance(item, dict) or set(item) != {"role", "database", "password"}:
            raise ValueError("Invalid application entry")
        role, database, password = item["role"], item["database"], item["password"]
        if not isinstance(role, str) or not NAME.fullmatch(role) or not isinstance(database, str) or not NAME.fullmatch(database):
            raise ValueError("Invalid application role or database")
        if not isinstance(password, str) or not password or "\x00" in password or "\n" in password or "\r" in password:
            raise ValueError("Application password is missing or invalid")
        if (role, database) in names or any(r == role or d == database for r, d in names):
            raise ValueError("Duplicate role or database")
        names.add((role, database))
    env = dict(os.environ, PGPASSFILE=args.passfile, PGSSLMODE="verify-full", PGSSLROOTCERT=args.ca, PGCONNECT_TIMEOUT="10")
    env.pop("PGPASSWORD", None)
    argv = ["psql", "-X", "-qAt", "-v", "ON_ERROR_STOP=1", "-h", args.host, "-p", str(args.port), "-U", args.admin, "-d", "postgres"]
    def run(sql):
        result = subprocess.run(argv, input=sql, text=True, env=env, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        if result.returncode:
            raise RuntimeError("PostgreSQL operation failed; verify endpoint, TLS, credentials and privileges")
        return result.stdout.strip()
    changed = False
    for item in items:
        role, database, password = item["role"], item["database"], item["password"]
        role_exists = run("SELECT 1 FROM pg_roles WHERE rolname = '" + role + "';") == "1"
        owner = run("SELECT pg_get_userbyid(datdba) FROM pg_database WHERE datname = '" + database + "';")
        if role_exists and run("SELECT rolcanlogin AND NOT (rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls) FROM pg_roles WHERE rolname = '" + role + "';") != "t":
            raise ValueError("Existing role has unsafe privileges: " + role)
        if role_exists and run("SELECT EXISTS (SELECT 1 FROM pg_auth_members WHERE member = (SELECT oid FROM pg_roles WHERE rolname = '" + role + "'));") != "f":
            raise ValueError("Existing role has role memberships: " + role)
        if owner and owner != role:
            raise ValueError("Existing database owner does not match requested role: " + database)
        if not role_exists:
            changed = True
            if not args.check:
                literal = "'" + password.replace("'", "''") + "'"
                run('SET standard_conforming_strings = on; CREATE ROLE "' + role + '" LOGIN PASSWORD ' + literal + ';')
        if not owner:
            changed = True
            if not args.check:
                run('CREATE DATABASE "' + database + '" OWNER "' + role + '";')
        public_access = bool(owner) and run("SELECT EXISTS (SELECT 1 FROM pg_database d, LATERAL aclexplode(COALESCE(d.datacl, acldefault('d', d.datdba))) a WHERE d.datname = '" + database + "' AND a.grantee = 0);") == "t"
        if not owner or public_access:
            changed = True
            if not args.check:
                run('REVOKE ALL ON DATABASE "' + database + '" FROM PUBLIC;')
    print(json.dumps({"changed": changed, "applications": len(items)}))


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, TypeError, KeyError, RuntimeError) as error:
        print("Provisioning stopped: " + str(error), file=sys.stderr)
        sys.exit(1)
