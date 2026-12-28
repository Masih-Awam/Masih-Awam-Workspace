#!/usr/bin/env node
// Packaged multicall connector + disposable SQLite protocol smoke for native AMD64 release builds.
import { spawnSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";

function arg(name) {
  const idx = process.argv.indexOf(name);
  return idx >= 0 ? process.argv[idx + 1] : undefined;
}
const binary = arg("--binary");
if (!binary) {
  console.error("usage: node scripts/release/dependency-smoke.mjs --binary <path> [--platform linux|darwin|windows]");
  process.exit(2);
}
const platform = arg("--platform") || process.platform;
const workspace = fs.mkdtempSync(path.join(os.tmpdir(), "mawam-connector-smoke-"));
const projectDbDir = path.join(workspace, "project-dbs");
fs.mkdirSync(projectDbDir, { recursive: true });
const env = { ...process.env, PROJECT_DB_DIR: projectDbDir, PROJECT_DB_HOSTS: "" };

function runConnector(engine, args = [], input = undefined) {
  const res = spawnSync(binary, ["_connector", engine, ...args], {
    env,
    input,
    encoding: "utf8",
    timeout: 60_000,
    maxBuffer: 1024 * 1024,
  });
  if (res.error) throw new Error(`${engine} spawn failed: ${res.error.message}`);
  if (res.status !== 0) throw new Error(`${engine} exited ${res.status}: ${(res.stderr || "").trim()}`);
  return (res.stdout || "").trim();
}
function runProtocol(engine, request) {
  const raw = runConnector(engine, [], JSON.stringify(request));
  try {
    return JSON.parse(raw);
  } catch (error) {
    throw new Error(`${engine} returned invalid protocol JSON: ${raw.slice(0, 200)} (${error.message})`);
  }
}

try {
  for (const engine of ["sqlite", "postgres", "mysql", "mariadb"]) {
    const info = JSON.parse(runConnector(engine, ["--info"]));
    if (info.engine !== engine || !info.driver || !info.version) {
      throw new Error(`unexpected ${engine} identity: ${JSON.stringify(info)}`);
    }
    console.log(`connector ${engine} ${info.driver} ${info.version}`);
  }
  const db = "data/smoke.db";
  const connection = { engine: "sqlite", database: db };
  const test = runProtocol("sqlite", { op: "test", test: connection });
  if (!test?.test?.ok) throw new Error(`sqlite test failed: ${JSON.stringify(test)}`);
  const apply = runProtocol("sqlite", {
    op: "data",
    data: {
      action: "apply",
      connection,
      tables: [{ name: "Items", columns: [{ name: "Title", type: "text", mandatory: true }] }],
    },
  });
  if (!apply?.data?.ok || !apply.data.applied) throw new Error(`sqlite apply failed: ${JSON.stringify(apply)}`);
  const insert = runProtocol("sqlite", {
    op: "data",
    data: { action: "insert", connection, table: "Items", values: { Title: "smoke-fixture" } },
  });
  if (!insert?.data?.ok || !insert.data.id) throw new Error(`sqlite insert failed: ${JSON.stringify(insert)}`);
  const list = runProtocol("sqlite", { op: "data", data: { action: "list", connection, table: "Items" } });
  if (!list?.data?.ok || !Array.isArray(list.data.rows) || !JSON.stringify(list.data.rows).includes("smoke-fixture")) {
    throw new Error(`sqlite list failed: ${JSON.stringify(list)}`);
  }
  const query = runProtocol("sqlite", {
    op: "data",
    data: { action: "query", connection, sql: "SELECT Title FROM Items", readOnly: true },
  });
  if (!query?.data?.ok || !JSON.stringify(query.data.rows).includes("smoke-fixture")) {
    throw new Error(`sqlite query failed: ${JSON.stringify(query)}`);
  }
  console.log(`native packaged connector/SQLite fixture smoke passed on ${platform}`);
} finally {
  fs.rmSync(workspace, { recursive: true, force: true });
}
