#!/usr/bin/env node
import { createHash } from "node:crypto";
import { existsSync, readFileSync } from "node:fs";
import path from "node:path";
import process from "node:process";
import { fileURLToPath } from "node:url";
import { EXPECTED_ASSETS, CHECKSUMS_ASSET } from "./publish.mjs";
import { parseChecksumManifest } from "./version.mjs";

export const PREDICATE_TYPE = "https://slsa.dev/provenance/v1";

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

function sha256File(file) {
  return createHash("sha256").update(readFileSync(file)).digest("hex");
}

function normalizeRepo(value) {
  let s = String(value ?? "").trim().toLowerCase();
  s = s.replace(/^https?:\/\/github\.com\//, "").replace(/\.git$/, "").replace(/\/+$/, "");
  return s;
}

function normalizeUrl(value) {
  return String(value ?? "").trim().toLowerCase().replace(/\/+$/, "");
}

function verifyEntry(entry, expected, subject) {
  if (!entry || typeof entry !== "object") return "entry is not an object";
  const result = entry.verificationResult;
  if (!result || typeof result !== "object") return "missing verificationResult";
  const statement = result.statement;
  if (!statement || typeof statement !== "object") return "missing verificationResult.statement";
  if (statement.predicateType !== PREDICATE_TYPE) return `unexpected predicate type ${String(statement.predicateType)}`;
  if (!Array.isArray(statement.subject) || statement.subject.length === 0) return "statement has no subjects";
  const matchingSubject = statement.subject.find((s) => s && s.digest && String(s.digest.sha256 ?? "").toLowerCase() === expected.sha256);
  if (!matchingSubject) return `statement subject digest does not match local ${expected.name} (${expected.sha256})`;

  const cert = result.signature?.certificate;
  if (!cert || typeof cert !== "object") return "missing signature certificate";
  const expectedRepoUrl = `https://github.com/${subject.repository.toLowerCase()}`;
  const expectedOwnerUrl = `https://github.com/${subject.repository.split("/")[0].toLowerCase()}`;
  if (normalizeUrl(cert.sourceRepositoryURI) !== expectedRepoUrl) return `certificate sourceRepositoryURI mismatch: ${String(cert.sourceRepositoryURI)}`;
  if (normalizeUrl(cert.sourceRepositoryOwnerURI) !== expectedOwnerUrl) return `certificate sourceRepositoryOwnerURI mismatch: ${String(cert.sourceRepositoryOwnerURI)}`;
  if (String(cert.sourceRepositoryRef ?? "") !== subject.ref) return `certificate sourceRepositoryRef mismatch: ${String(cert.sourceRepositoryRef)}`;
  if (String(cert.sourceRepositoryDigest ?? "").toLowerCase() !== subject.revision.toLowerCase()) return "certificate sourceRepositoryDigest mismatch";
  const signerSuffix = `${subject.repository.toLowerCase()}/${subject.workflow.replace(/^\/+/, "").toLowerCase()}@${subject.ref.toLowerCase()}`;
  const san = String(cert.subjectAlternativeName ?? "").toLowerCase();
  if (!san.includes(signerSuffix)) return `certificate subjectAlternativeName does not match expected signer workflow ${subject.workflow}`;

  const buildDef = statement.predicate?.buildDefinition;
  const workflow = buildDef?.externalParameters?.workflow;
  if (!workflow || typeof workflow !== "object") return "missing SLSA workflow external parameters";
  if (normalizeRepo(workflow.repository) !== subject.repository.toLowerCase()) return "predicate workflow repository mismatch";
  if (String(workflow.ref ?? "") !== subject.ref) return "predicate workflow ref mismatch";
  if (String(workflow.path ?? "").replace(/^\/+/, "") !== subject.workflow.replace(/^\/+/, "")) return "predicate workflow path mismatch";
  return "";
}

/**
 * Validates gh-attestation-verify JSON outputs for all release subjects: exact local
 * SHA-256 subject digest, certificate source repository/ref/digest and signer workflow,
 * and SLSA v1 predicate workflow identity. Throws on any missing/invalid evidence.
 */
export function verifyAttestations({
  assetsDir,
  sbom,
  checksums,
  attestationsDir,
  revision,
  repository,
  ref,
  workflow,
  read = readFileSync,
  exists = existsSync,
}) {
  for (const [key, value] of Object.entries({ assetsDir, sbom, checksums, attestationsDir, revision, repository, ref, workflow })) {
    if (!String(value ?? "").trim()) throw new Error(`${key} is required for attestation verification`);
  }
  const subjectContext = { revision: String(revision), repository: String(repository), ref: String(ref), workflow: String(workflow) };
  const files = [];
  for (const name of EXPECTED_ASSETS) files.push({ name, file: path.join(assetsDir, name) });
  files.push({ name: CHECKSUMS_ASSET, file: checksums });
  files.push({ name: "sbom.cdx.json", file: sbom });
  for (const item of files) {
    if (!exists(item.file)) throw new Error(`missing release subject file ${item.file}`);
    item.sha256 = createHash("sha256").update(read(item.file)).digest("hex");
  }
  const manifest = parseChecksumManifest(read(checksums, "utf8"));
  const assetNames = EXPECTED_ASSETS.slice().sort();
  if (JSON.stringify([...manifest.keys()].sort()) !== JSON.stringify(assetNames)) {
    throw new Error("release checksums subject does not contain exactly the six expected assets");
  }
  for (const item of files.filter((f) => EXPECTED_ASSETS.includes(f.name))) {
    if (manifest.get(item.name) !== item.sha256) throw new Error(`release checksums digest mismatch for ${item.name}`);
  }
  const verified = [];
  for (const item of files) {
    const evidenceFile = path.join(attestationsDir, `${item.name}.json`);
    if (!exists(evidenceFile)) throw new Error(`missing attestation verification evidence ${evidenceFile}`);
    let entries;
    try {
      entries = JSON.parse(read(evidenceFile, "utf8"));
    } catch (error) {
      throw new Error(`attestation verification evidence for ${item.name} is not valid JSON: ${error.message}`);
    }
    if (!Array.isArray(entries) || entries.length === 0) throw new Error(`attestation verification evidence for ${item.name} is empty`);
    let accepted = false;
    const reasons = [];
    for (const entry of entries) {
      const reason = verifyEntry(entry, item, subjectContext);
      if (!reason) { accepted = true; break; }
      reasons.push(reason);
    }
    if (!accepted) throw new Error(`attestation verification failed for ${item.name}: ${reasons[0] ?? "no matching attestation"}`);
    verified.push({ name: item.name, sha256: item.sha256, attestations: entries.length });
  }
  return { verified, revision: subjectContext.revision, repository: subjectContext.repository, ref: subjectContext.ref, workflow: subjectContext.workflow };
}

function main() {
  const args = parseArgs(process.argv.slice(2));
  const summary = verifyAttestations({
    assetsDir: args["assets-dir"] ?? "",
    sbom: args.sbom ?? "",
    checksums: args.checksums ?? "",
    attestationsDir: args["attestations-dir"] ?? "",
    revision: args.revision ?? "",
    repository: args.repository ?? "",
    ref: args.ref ?? "",
    workflow: args.workflow ?? "",
  });
  process.stdout.write(`${JSON.stringify(summary)}\n`);
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  try {
    main();
  } catch (error) {
    console.error(`verify-attestations: ${error instanceof Error ? error.message : String(error)}`);
    process.exit(1);
  }
}
