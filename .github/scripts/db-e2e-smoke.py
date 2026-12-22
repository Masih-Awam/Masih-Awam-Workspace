#!/usr/bin/env python3
"""End-to-end DB connectivity smoke test against live app -> sandbox -> DB containers."""

import http.cookiejar
import json
import os
import sys
import urllib.error
import urllib.request

BASE_URL = os.environ.get("BASE_URL", "http://127.0.0.1:8787").rstrip("/")
ADMIN_EMAIL = os.environ.get("ADMIN_EMAIL", "admin@masihawam.com")
ADMIN_PASSWORD = os.environ.get("ADMIN_PASSWORD", "")
if not ADMIN_PASSWORD:
    print("FAIL: ADMIN_PASSWORD environment variable must be set", file=sys.stderr)
    sys.exit(1)

jar = http.cookiejar.CookieJar()
opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(jar))


def req(method: str, path: str, body=None):
    url = f"{BASE_URL}{path}"
    data = None
    headers = {"Origin": BASE_URL}
    if body is not None:
        data = json.dumps(body).encode("utf-8")
        headers["Content-Type"] = "application/json"
    request = urllib.request.Request(url, data=data, headers=headers, method=method)
    try:
        with opener.open(request, timeout=30) as resp:
            raw = resp.read().decode("utf-8")
            return resp.status, (json.loads(raw) if raw else None)
    except urllib.error.HTTPError as exc:
        raw = exc.read().decode("utf-8", errors="replace")
        try:
            parsed = json.loads(raw) if raw else None
        except json.JSONDecodeError:
            parsed = raw
        return exc.code, parsed


def must(cond: bool, msg: str):
    if not cond:
        print(f"FAIL: {msg}", file=sys.stderr)
        sys.exit(1)


def main():
    # 1. Login
    status, data = req("POST", "/api/v1/login", {"email": ADMIN_EMAIL, "password": ADMIN_PASSWORD})
    must(status == 204, f"login expected 204, got {status}: {data}")
    print("OK: login")

    # 2. Install all 4 connectors & verify list
    expected_engines = {"sqlite", "postgres", "mysql", "mariadb"}
    for engine in sorted(expected_engines):
        status, data = req("POST", f"/api/v1/connectors/{engine}/install", {})
        must(status == 200 and data.get("installed"), f"install {engine} failed: {status} {data}")
    status, items = req("GET", "/api/v1/connectors")
    must(status == 200 and isinstance(items, list), f"list connectors failed: {status} {items}")
    got_engines = {item.get("engine") for item in items}
    must(got_engines == expected_engines, f"expected engines {expected_engines}, got {got_engines}")
    must(all(item.get("installed") for item in items), f"not all connectors installed: {items}")
    print("OK: installed and verified connectors:", sorted(got_engines))

    # 3. E2E matrix across all 4 engines
    cases = [
        {
            "engine": "sqlite",
            "conn": {"engine": "sqlite", "database": "e2e-smoke.db"},
            "expect_msg": "",
            "schema": "",
            "select_sql": 'SELECT "Code" FROM "SmokeItem" LIMIT 5',
            "insert_sql": 'INSERT INTO "SmokeItem" ("Code") VALUES (\'NOPE\')',
        },
        {
            "engine": "postgres",
            "conn": {
                "engine": "postgres",
                "host": os.environ.get("TEST_POSTGRES_HOST", "127.0.0.1"),
                "port": int(os.environ.get("TEST_POSTGRES_PORT", "5432")),
                "database": os.environ.get("TEST_POSTGRES_DB", "shared"),
                "username": os.environ.get("TEST_POSTGRES_USER", "postgres"),
                "password": os.environ.get("TEST_POSTGRES_PASSWORD", "postgres"),
                "schema": "public",
                "ssl": {"mode": "disable"},
            },
            "expect_msg": "PostgreSQL",
            "schema": "public",
            "select_sql": 'SELECT "Code" FROM "public"."SmokeItem" LIMIT 5',
            "insert_sql": 'INSERT INTO "public"."SmokeItem" ("Code") VALUES (\'NOPE\')',
        },
        {
            "engine": "mysql",
            "conn": {
                "engine": "mysql",
                "host": os.environ.get("TEST_MYSQL_HOST", "127.0.0.1"),
                "port": int(os.environ.get("TEST_MYSQL_PORT", "3307")),
                "database": os.environ.get("TEST_MYSQL_DB", "shared"),
                "username": os.environ.get("TEST_MYSQL_USER", "mysql"),
                "password": os.environ.get("TEST_MYSQL_PASSWORD", "mysql"),
                "ssl": {"mode": "DISABLED"},
            },
            "expect_msg": "MySQL",
            "schema": "",
            "select_sql": "SELECT `Code` FROM `SmokeItem` LIMIT 5",
            "insert_sql": "INSERT INTO `SmokeItem` (`Code`) VALUES ('NOPE')",
        },
        {
            "engine": "mariadb",
            "conn": {
                "engine": "mariadb",
                "host": os.environ.get("TEST_MARIADB_HOST", "127.0.0.1"),
                "port": int(os.environ.get("TEST_MARIADB_PORT", "3308")),
                "database": os.environ.get("TEST_MARIADB_DB", "shared"),
                "username": os.environ.get("TEST_MARIADB_USER", "mariadb"),
                "password": os.environ.get("TEST_MARIADB_PASSWORD", "mariadb"),
                "ssl": {"mode": "DISABLED"},
            },
            "expect_msg": "MariaDB",
            "schema": "",
            "select_sql": "SELECT `Code` FROM `SmokeItem` LIMIT 5",
            "insert_sql": "INSERT INTO `SmokeItem` (`Code`) VALUES ('NOPE')",
        },
    ]

    for c in cases:
        eng = c["engine"]
        pid = f"e2e-{eng}"

        # a) Test connection
        status, res = req("POST", "/api/v1/db/test", c["conn"])
        must(status == 200 and res.get("ok") is True, f"{eng} db/test failed: {status} {res}")
        if c["expect_msg"]:
            must(c["expect_msg"] in res.get("message", ""), f"{eng} unexpected test msg: {res}")
        if eng == "postgres":
            must("public" in (res.get("schemas") or []), f"postgres schemas missing public: {res}")
        print(f"OK: {eng} /api/v1/db/test -> {res.get('message')}")

        # b) Create project
        proj_doc = {
            "id": pid,
            "name": f"E2E {eng}",
            "description": "CI connectivity smoke test",
            "kind": "database",
            "stackId": eng,
            "colorId": "amber",
            "updatedAt": 1000,
            "database": {
                "engine": eng,
                "schema": c["schema"],
            },
            "schemas": [c["schema"]] if c["schema"] else [],
            "elements": [
                {
                    "id": "ent-smoke",
                    "kind": "entity",
                    "name": "SmokeItem",
                    "schema": c["schema"],
                    "attributes": [
                        {
                            "name": "Code",
                            "dataType": "text",
                            "length": 40,
                            "mandatory": True,
                        }
                    ],
                }
            ],
        }
        status, res = req("POST", "/api/v1/projects", proj_doc)
        must(status == 201, f"{eng} create project failed: {status} {res}")

        # c) Save connection
        status, res = req("PUT", f"/api/v1/projects/{pid}/connection", c["conn"])
        must(status == 200, f"{eng} save connection failed: {status} {res}")

        # d) 1-Click Publish: dry-run to obtain planFingerprint, then apply with fingerprint
        status, preview = req("POST", f"/api/v1/projects/{pid}/publish", {"dryRun": True})
        fp = preview.get("planFingerprint")
        must(status == 200 and preview.get("ok") is True and bool(fp), f"{eng} dryRun preview missing planFingerprint: {status} {preview}")

        status, res = req("POST", f"/api/v1/projects/{pid}/publish", {"dryRun": False, "planFingerprint": fp})
        must(status == 200 and res.get("ok") is True and res.get("applied") is True, f"{eng} publish failed: {status} {res}")

        # e) 2nd Publish dry-run -> idempotent (hasChanges: false)
        status, res = req("POST", f"/api/v1/projects/{pid}/publish", {"dryRun": True})
        must(status == 200 and res.get("ok") is True and res.get("hasChanges") is False, f"{eng} dryRun not idempotent: {status} {res}")

        # f) Read-only SELECT passes
        status, res = req("POST", f"/api/v1/projects/{pid}/query", {
            "sql": c["select_sql"],
            "schema": c["schema"],
            "readOnly": True,
            "maxRows": 50,
        })
        must(status == 200 and res.get("ok") is True, f"{eng} readOnly SELECT failed: {status} {res}")

        # g) Read-only INSERT blocked
        status, res = req("POST", f"/api/v1/projects/{pid}/query", {
            "sql": c["insert_sql"],
            "schema": c["schema"],
            "readOnly": True,
            "maxRows": 50,
        })
        must(status == 200 and res.get("ok") is False, f"{eng} readOnly INSERT was not blocked: {status} {res}")

        # h) Delete project
        status, res = req("DELETE", f"/api/v1/projects/{pid}", {})
        must(status == 204, f"{eng} delete project failed: {status} {res}")
        print(f"OK: {eng} E2E publish + idempotent dry-run + read-only query + cleanup")


if __name__ == "__main__":
    main()
