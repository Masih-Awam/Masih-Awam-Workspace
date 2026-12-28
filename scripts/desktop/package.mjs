#!/usr/bin/env node
import path from "node:path";
import process from "node:process";
import { fileURLToPath } from "node:url";
import { parseArgs } from "./common.mjs";
import { packageLinux } from "./linux.mjs";
import { packageWindows } from "./windows.mjs";
import { packageDarwin } from "./darwin.mjs";

export async function packageDesktop({ platform, version, revision, outDir, cliBinary, verbose = true }) {
  if (!platform || !version || !revision || !outDir) {
    throw new Error("--platform, --version, --revision and --out-dir are required");
  }
  if (platform === "linux") return packageLinux({ version, revision, outDir, cliBinary, verbose });
  if (platform === "windows") return packageWindows({ version, revision, outDir, cliBinary, verbose });
  if (platform === "darwin") return packageDarwin({ version, revision, outDir, cliBinary, verbose });
  throw new Error(`unsupported desktop platform: ${platform}`);
}

async function main() {
  const args = parseArgs(process.argv.slice(2));
  const result = await packageDesktop({
    platform: args.platform,
    version: args.version,
    revision: args.revision,
    outDir: args["out-dir"],
    cliBinary: args["cli-binary"],
  });
  process.stdout.write(`${JSON.stringify(result)}\n`);
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  main().catch((error) => {
    console.error(`desktop package: ${error instanceof Error ? error.message : String(error)}`);
    process.exit(1);
  });
}
