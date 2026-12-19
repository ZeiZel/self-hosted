"""Reconcile only database tenants referenced by the approved release graph."""
import json
import os
import re
import ssl
import stat
from pathlib import Path


def private(path):
    if not Path(path).is_absolute():
        raise ValueError("Vault Agent file must use an absolute path")
    with os.fdopen(os.open(path, os.O_RDONLY | os.O_NOFOLLOW), encoding="utf-8") as file:
        info = os.fstat(file.fileno())
        if not stat.S_ISREG(info.st_mode) or info.st_uid != os.geteuid() or info.st_mode & 0o077:
            raise ValueError("Expected private Vault Agent credentials")
        return json.load(file)


def bindings(lock):
    targets = {}
    taken = set()
    for entry in lock.get("providers", []):
        provider = entry["provider"]
        engine = provider["capability"]
        if engine not in ("postgresql", "mysql", "mongodb", "clickhouse") or not entry["consumers"]:
            continue
        if provider["mode"] == "external":
            continue
        source = private(os.environ["SELFHOST_DATABASE_BINDINGS"])[provider["id"]]
        for field in ("environment", "cluster", "context"):
            if lock[field] != source[field]:
                raise ValueError("Database provisioning scope differs from the plan")
        if source["release"] != provider["release"] or source["engine"] != engine:
            raise ValueError("Database provider does not match the reviewed release")
        if not re.fullmatch(r"[a-z0-9-]+\.db\.svc\.cluster\.local", source["host"]):
            raise ValueError("Expected a database namespace service")
        for consumer in sorted(set(entry["consumers"])):
            tenant = source["consumers"][consumer]
            for field in ("database", "role"):
                value = tenant[field]
                if not re.fullmatch("[a-z][a-z0-9_]{0,30}", value) or value in {
                        source["admin"], "root", "admin", "postgres", "template0", "template1",
                        "local", "config", "default", "system", "mysql", "information_schema"}:
                    raise ValueError("Invalid or reserved database tenant identifier")
                key = (source["host"], field, value)
                if key in taken:
                    raise ValueError("Database or login is shared by multiple consumers")
                taken.add(key)
            if not tenant["password"] or not source["password"]:
                raise ValueError("Missing Vault credentials")
            targets.setdefault(consumer, []).append((source, tenant))
    return targets


def postgres(c, t):
    import psycopg
    from psycopg import sql
    role, db = t["role"], t["database"]
    with psycopg.connect(host=c["host"], port=c["port"], dbname="postgres", user=c["admin"],
                         password=c["password"], sslmode="verify-full", sslrootcert=c["ca"],
                         connect_timeout=10, autocommit=True) as conn:
        with conn.cursor() as cur:
            cur.execute("SELECT rolcanlogin AND NOT (rolsuper OR rolcreatedb OR rolcreaterole OR "
                        "rolreplication OR rolbypassrls) AND NOT EXISTS (SELECT 1 FROM pg_auth_members "
                        "WHERE member=pg_roles.oid) FROM pg_roles WHERE rolname=%s", [role])
            existing = cur.fetchone()
            cur.execute("SELECT pg_get_userbyid(datdba) FROM pg_database WHERE datname=%s", [db])
            owner = cur.fetchone()
            if existing and not existing[0] or owner and owner[0] != role:
                raise ValueError("Conflicting PostgreSQL tenant")
            if not existing:
                cur.execute(sql.SQL("CREATE ROLE {} LOGIN PASSWORD {}").format(sql.Identifier(role), sql.Literal(t["password"])))
            name, login = sql.Identifier(db), sql.Identifier(role)
            if not owner:
                cur.execute(sql.SQL("CREATE DATABASE {} OWNER {}").format(name, login))
            cur.execute(sql.SQL("REVOKE ALL ON DATABASE {} FROM PUBLIC").format(name))
            cur.execute(sql.SQL("GRANT CONNECT ON DATABASE {} TO {}").format(name, login))


def mysql(c, t):
    import pymysql
    role, db = t["role"], t["database"]
    with pymysql.connect(host=c["host"], port=c["port"], user=c["admin"], password=c["password"],
                         ssl=ssl.create_default_context(cafile=c["ca"]), connect_timeout=10) as conn:
        with conn.cursor() as cur:
            cur.execute("SELECT Host FROM mysql.user WHERE User=%s", (role,))
            hosts = cur.fetchall()
            if hosts:
                if hosts != (("%",),):
                    raise ValueError("Unexpected MySQL tenant scope")
                cur.execute("SHOW GRANTS FOR %s@%s", (role, "%"))
                for grant, in cur.fetchall():
                    if not (grant.startswith("GRANT USAGE ON *.* TO ") or
                            grant.startswith("GRANT ALL PRIVILEGES ON " + chr(96) + db + chr(96) + ".* TO ")) or "WITH GRANT OPTION" in grant:
                        raise ValueError("Unexpected existing grants")
            else:
                cur.execute("SELECT 1 FROM information_schema.schemata WHERE schema_name=%s", (db,))
                if cur.fetchone():
                    raise ValueError("Manual database adoption required")
                cur.execute("CREATE USER %s@%s IDENTIFIED BY %s REQUIRE SSL", (role, "%", t["password"]))
            quoted = chr(96) + db + chr(96)
            cur.execute("CREATE DATABASE IF NOT EXISTS " + quoted)
            # Escape wildcard characters interpreted by MySQL database-level GRANT.
            scoped = quoted.replace("_", "\\_")
            cur.execute("GRANT ALL PRIVILEGES ON " + scoped + ".* TO %s@%s", (role, "%"))


def mongodb(c, t):
    from pymongo import MongoClient
    role, db = t["role"], t["database"]
    with MongoClient(c["host"], c["port"], username=c["admin"], password=c["password"], authSource="admin",
                     tls=True, tlsCAFile=c["ca"], serverSelectionTimeoutMS=10000) as client:
        roles = [{"role": "readWrite", "db": db}]
        users = client[db].command("usersInfo", role)["users"]
        if not users:
            if client[db].list_collection_names():
                raise ValueError("Manual MongoDB adoption required")
            client[db].command("createUser", role, pwd=t["password"], roles=roles)
        elif users[0]["roles"] != roles:
            raise ValueError("Conflicting MongoDB grants")


def clickhouse(c, t):
    import clickhouse_connect
    role, db = t["role"], t["database"]
    client = clickhouse_connect.get_client(host=c["host"], port=c["port"], username=c["admin"],
        password=c["password"], secure=True, verify=True, ca_cert=c["ca"], connect_timeout=10)
    try:
        existing = client.query("SELECT name FROM system.users WHERE name={name:String}", parameters={"name": role}).result_rows
        if existing:
            grants = client.query("SELECT database,grant_option FROM system.grants WHERE user_name={name:String}", parameters={"name": role}).result_rows
            inherited = client.query("SELECT role_name FROM system.role_grants WHERE user_name={name:String}", parameters={"name": role}).result_rows
            if inherited or any(database != db or option for database, option in grants):
                raise ValueError("Conflicting ClickHouse grants")
        else:
            if client.query("SELECT name FROM system.databases WHERE name={name:String}", parameters={"name":db}).result_rows:
                raise ValueError("Manual ClickHouse adoption required")
            client.command("CREATE USER " + role + " IDENTIFIED WITH sha256_password BY %(password)s", parameters={"password":t["password"]})
        client.command("CREATE DATABASE IF NOT EXISTS " + db)
        client.command("GRANT SELECT, INSERT, CREATE TABLE, ALTER TABLE, DROP TABLE ON " + db + ".* TO " + role)
    finally:
        client.close()


def provision(entries):
    for source, tenant in entries:
        try:
            {"postgresql": postgres, "mysql": mysql, "mongodb": mongodb, "clickhouse": clickhouse}[source["engine"]](source, tenant)
        except Exception:
            raise RuntimeError("Tenant provisioning stopped. Review database ownership, TLS and provider bindings.") from None
