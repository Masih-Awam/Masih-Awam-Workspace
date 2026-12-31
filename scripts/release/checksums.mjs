#!/usr/bin/env node
import { mkdirSync, writeFileSync } from "node:fs";
import path from "node:path";
import process from "node:process";
import { fileURLToPath } from "node:url";
import { buildChecksumsAsset, collectLocalAssets } from "./publish.mjs";

export function parseArgs(argv) {
  const args = {};
  for (let i = 0; i < argv.length; i += 1) {
    const key = argv[i];
    if (!key.startsWith("--")) throw new Error(`unexpected argument: ${key}`);
    const value = argv[i + 1];
    if (value === undefined || value.startsWith("--")) throw new Error(`missing value for ${key}`);
    args[key.slice(2)] = value;
    i += 1;
  }
  return args;
}

export function prepareChecksums({ assetsDir, out = "" }) {
  if (!assetsDir) throw new Error("assetsDir is required");
  const assets = collectLocalAssets(assetsDir);
  const checksumAsset = buildChecksumsAsset(assets);
  if (out) {
    mkdirSync(path.dirname(path.resolve(out)), { recursive: true });
    writeFileSync(out, checksumAsset.buffer, { mode: 0o644 });
  }
  return checksumAsset;
}

function main() {
  const args = parseArgs(process.argv.slice(2));
  const assetsDir = args["assets-dir"] ?? "";
  const out = args.out ?? "";
  if (!assetsDir || !out) throw new Error("--assets-dir and --out are required");
  const checksumAsset = prepareChecksums({ assetsDir, out });
  process.stdout.write(`${JSON.stringify({ out, sha256: checksumAsset.sha256, assets: 6 })}\n`);
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  try {
    main();
  } catch (error) {
    console.error(`checksums: ${error instanceof Error ? error.message : String(error)}`);
    process.exit(1);
  }
}
