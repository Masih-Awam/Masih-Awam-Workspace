#!/usr/bin/env node
import { appendFileSync, readFileSync } from "node:fs";
import path from "node:path";
import process from "node:process";
import { fileURLToPath } from "node:url";
import { nextPatchVersion } from "./version.mjs";

export const DEV_VERSION = "0.0.0-dev";
export const MAIN_REF = "refs/heads/main";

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

export function resolveVersion({ ref, revision, tags = [] }) {
  if (!revision) throw new Error("missing --revision");
  if (ref === MAIN_REF) {
    const next = nextPatchVersion(tags);
    return { version: next.version, tag: next.tag, revision, publish: "true", ref, isMain: true };
  }
  return { version: DEV_VERSION, tag: "", revision, publish: "false", ref, isMain: false };
}

export function readTagsFile(file) {
  if (!file) return [];
  return readFileSync(file, "utf8")
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter(Boolean);
}

export function writeGithubOutputs(file, outputs) {
  if (!file) return;
  const lines = Object.entries(outputs).map(([key, value]) => `${key}=${String(value).replace(/\r?\n/g, " ")}`);
  appendFileSync(file, `${lines.join("\n")}\n`, "utf8");
}

function main() {
  const args = parseArgs(process.argv.slice(2));
  const result = resolveVersion({
    ref: args.ref ?? process.env.GITHUB_REF ?? "",
    revision: args.revision ?? process.env.GITHUB_SHA ?? "",
    tags: readTagsFile(args["tags-file"]),
  });
  if (args["github-output"]) {
    writeGithubOutputs(args["github-output"], {
      version: result.version,
      tag: result.tag,
      revision: result.revision,
      publish: result.publish,
      is_main: result.isMain ? "true" : "false",
    });
  }
  process.stdout.write(`${JSON.stringify({ version: result.version, tag: result.tag, revision: result.revision, publish: result.publish, is_main: result.isMain })}\n`);
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  try {
    main();
  } catch (error) {
    console.error(`resolve-version: ${error instanceof Error ? error.message : String(error)}`);
    process.exit(1);
  }
}
