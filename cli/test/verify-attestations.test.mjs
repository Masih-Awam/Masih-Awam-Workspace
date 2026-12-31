import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { createHash } from "node:crypto";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import { verifyAttestations, PREDICATE_TYPE } from "../../scripts/release/verify-attestations.mjs";
import { CHECKSUMS_ASSET, EXPECTED_ASSETS, buildChecksumsAsset, collectLocalAssets } from "../../scripts/release/publish.mjs";

const REPO = "Masih-Awam/Masih-Awam-Workspace";
const REV = "a".repeat(40);
const REF = "refs/heads/main";
const WORKFLOW = ".github/workflows/ci.yml";

function sha(bytes) { return createHash("sha256").update(bytes).digest("hex"); }
function syntheticAsset(name) {
  const tail = Buffer.from(`binary:${name}`, "utf8");
  if (name.endsWith(".dmg")) {
    const buf = Buffer.alloc(1200 + tail.length, 0); buf.write("koly", buf.length - 512, "ascii"); tail.copy(buf, 16); return buf;
  }
  if (name.endsWith(".exe")) {
    const buf = Buffer.alloc(256 + tail.length, 0); buf[0] = 0x4d; buf[1] = 0x5a; buf.writeUInt32LE(0x80, 0x3c); buf.write("PE\0\0", 0x80, "ascii"); buf.writeUInt16LE(0x8664, 0x84); tail.copy(buf, 200); return buf;
  }
  if (name === "mawam-cli-macos-amd64") {
    const buf = Buffer.alloc(128 + tail.length, 0); buf.writeUInt32LE(0xfeedfacf, 0); buf.writeUInt32LE(0x01000007, 4); tail.copy(buf, 64); return buf;
  }
  const buf = Buffer.alloc(128 + tail.length, 0); buf[0] = 0x7f; buf[1] = 0x45; buf[2] = 0x4c; buf[3] = 0x46; buf[4] = 2; buf[5] = 1; buf.writeUInt16LE(0x3e, 18);
  if (name.endsWith(".AppImage")) buf.write("AI\x02", 8, "ascii");
  tail.copy(buf, 64); return buf;
}
function makeEntry(digest, overrides = {}) {
  const cert = {
    sourceRepositoryURI: `https://github.com/${REPO}`,
    sourceRepositoryOwnerURI: `https://github.com/${REPO.split("/")[0]}`,
    sourceRepositoryRef: REF,
    sourceRepositoryDigest: REV,
    subjectAlternativeName: `https://github.com/${REPO}/${WORKFLOW}@${REF}`,
    ...(overrides.cert ?? {}),
  };
  const workflow = { repository: `https://github.com/${REPO}`, ref: REF, path: WORKFLOW, ...(overrides.workflow ?? {}) };
  return {
    attestation: { bundle: { mediaType: "application/vnd.dev.sigstore.bundle+json;version=0.3" } },
    verificationResult: {
      mediaType: "application/vnd.dev.sigstore.bundle+json;version=0.3",
      signature: { certificate: cert },
      statement: {
        type: "https://in-toto.io/Statement/v1",
        predicateType: overrides.predicateType ?? PREDICATE_TYPE,
        subject: overrides.subject ?? [{ name: overrides.subjectName ?? "artifact", digest: { sha256: overrides.digest ?? digest } }],
        predicate: { buildDefinition: { externalParameters: { workflow } } },
      },
    },
  };
}
function setup() {
  const root = mkdtempSync(path.join(os.tmpdir(), "mawam-att-verify-"));
  const assetsDir = path.join(root, "assets");
  const attDir = path.join(root, "attestations");
  mkdirSync(assetsDir, { recursive: true });
  mkdirSync(attDir, { recursive: true });
  for (const name of EXPECTED_ASSETS) writeFileSync(path.join(assetsDir, name), syntheticAsset(name));
  const checksumAsset = buildChecksumsAsset(collectLocalAssets(assetsDir));
  const checksums = path.join(root, "checksums.txt");
  const sbom = path.join(root, "sbom.cdx.json");
  writeFileSync(checksums, checksumAsset.buffer);
  writeFileSync(sbom, JSON.stringify({ bomFormat: "CycloneDX", specVersion: "1.6", components: [] }));
  const files = [
    ...EXPECTED_ASSETS.map((name) => ({ name, file: path.join(assetsDir, name) })),
    { name: CHECKSUMS_ASSET, file: checksums },
    { name: "sbom.cdx.json", file: sbom },
  ];
  const entries = {};
  for (const item of files) {
    entries[item.name] = makeEntry(sha(readFileSync(item.file)), { subject: [{ name: item.name, digest: { sha256: sha(readFileSync(item.file)) } }] });
    writeFileSync(path.join(attDir, `${item.name}.json`), JSON.stringify([entries[item.name]]));
  }
  const params = { assetsDir, sbom, checksums, attestationsDir: attDir, revision: REV, repository: REPO, ref: REF, workflow: WORKFLOW };
  return { root, params, entries, files, attDir, checksums, sbom };
}

test("verifyAttestations accepts complete exact-digest source/workflow attestations", () => {
  const fx = setup();
  try {
    const summary = verifyAttestations(fx.params);
    assert.equal(summary.verified.length, 8);
    assert.equal(summary.revision, REV);
    assert.equal(summary.repository, REPO);
    assert.equal(summary.ref, REF);
    assert.equal(summary.workflow, WORKFLOW);
  } finally { rmSync(fx.root, { recursive: true, force: true }); }
});

test("verifyAttestations rejects digest, source, workflow, predicate, checksum and evidence failures", () => {
  for (const [label, mutate] of [
    ["wrong-subject-digest", (fx) => rewriteEvidence(fx, "mawam-cli-linux-amd64", (e) => { e.verificationResult.statement.subject[0].digest.sha256 = "0".repeat(64); })],
    ["wrong-source-digest", (fx) => rewriteEvidence(fx, "mawam-cli-macos-amd64", (e) => { e.verificationResult.signature.certificate.sourceRepositoryDigest = "b".repeat(40); })],
    ["wrong-source-repository", (fx) => rewriteEvidence(fx, "mawam-cli-windows-amd64.exe", (e) => { e.verificationResult.signature.certificate.sourceRepositoryURI = "https://github.com/evil/repo"; })],
    ["wrong-source-owner", (fx) => rewriteEvidence(fx, "mawam-desktop-linux-amd64.AppImage", (e) => { e.verificationResult.signature.certificate.sourceRepositoryOwnerURI = "https://github.com/evil"; })],
    ["wrong-source-ref", (fx) => rewriteEvidence(fx, "mawam-desktop-macos-amd64.dmg", (e) => { e.verificationResult.signature.certificate.sourceRepositoryRef = "refs/heads/dev"; })],
    ["wrong-signer-workflow", (fx) => rewriteEvidence(fx, "mawam-desktop-windows-amd64-setup.exe", (e) => { e.verificationResult.signature.certificate.subjectAlternativeName = `https://github.com/${REPO}/.github/workflows/other.yml@${REF}`; })],
    ["wrong-predicate-type", (fx) => rewriteEvidence(fx, "checksums.txt", (e) => { e.verificationResult.statement.predicateType = "https://example.invalid/predicate"; })],
    ["wrong-predicate-workflow-path", (fx) => rewriteEvidence(fx, "sbom.cdx.json", (e) => { e.verificationResult.statement.predicate.buildDefinition.externalParameters.workflow.path = "other.yml"; })],
    ["wrong-predicate-workflow-ref", (fx) => rewriteEvidence(fx, "checksums.txt", (e) => { e.verificationResult.statement.predicate.buildDefinition.externalParameters.workflow.ref = "refs/heads/dev"; })],
    ["wrong-predicate-workflow-repo", (fx) => rewriteEvidence(fx, "sbom.cdx.json", (e) => { e.verificationResult.statement.predicate.buildDefinition.externalParameters.workflow.repository = "https://github.com/evil/repo"; })],
    ["empty-evidence", (fx) => writeFileSync(path.join(fx.attDir, "mawam-cli-linux-amd64.json"), "[]")],
    ["malformed-evidence", (fx) => writeFileSync(path.join(fx.attDir, "sbom.cdx.json.json"), "{not-json")],
    ["missing-evidence", (fx) => rmSync(path.join(fx.attDir, "checksums.txt.json"))],
    ["checksum-manifest-mismatch", (fx) => writeFileSync(fx.checksums, "0".repeat(64) + "  mawam-cli-linux-amd64\n")],
  ]) {
    const fx = setup();
    try {
      mutate(fx);
      assert.throws(() => verifyAttestations(fx.params), /./, `expected failure for ${label}`);
    } finally { rmSync(fx.root, { recursive: true, force: true }); }
  }
});

test("verification failure can be corrected and retried deterministically", () => {
  const fx = setup();
  try {
    const evidence = path.join(fx.attDir, "mawam-cli-linux-amd64.json");
    const original = readFileSync(evidence, "utf8");
    writeFileSync(evidence, JSON.stringify([makeEntry("1".repeat(64))]));
    assert.throws(() => verifyAttestations(fx.params), /does not match local/);
    writeFileSync(evidence, original);
    assert.equal(verifyAttestations(fx.params).verified.length, 8);
    assert.equal(verifyAttestations(fx.params).verified.length, 8);
  } finally { rmSync(fx.root, { recursive: true, force: true }); }
});

function rewriteEvidence(fx, name, mutate) {
  const p = path.join(fx.attDir, `${name}.json`);
  const entries = JSON.parse(readFileSync(p, "utf8"));
  mutate(entries[0]);
  writeFileSync(p, JSON.stringify(entries));
}

test("verify-attestations CLI succeeds on valid evidence and fails closed otherwise", () => {
  const fx = setup();
  try {
    const script = path.resolve(import.meta.dirname, "../../scripts/release/verify-attestations.mjs");
    const args = [
      script,
      "--assets-dir", fx.params.assetsDir,
      "--sbom", fx.params.sbom,
      "--checksums", fx.params.checksums,
      "--attestations-dir", fx.params.attestationsDir,
      "--revision", REV,
      "--repository", REPO,
      "--ref", REF,
      "--workflow", WORKFLOW,
    ];
    let res = spawnSync(process.execPath, args, { encoding: "utf8" });
    assert.equal(res.status, 0, res.stderr);
    const summary = JSON.parse(res.stdout);
    assert.equal(summary.verified.length, 8);
    rewriteEvidence(fx, "mawam-cli-linux-amd64", (e) => { e.verificationResult.statement.subject[0].digest.sha256 = "2".repeat(64); });
    res = spawnSync(process.execPath, args, { encoding: "utf8" });
    assert.notEqual(res.status, 0);
    assert.match(res.stderr, /does not match local/);
  } finally { rmSync(fx.root, { recursive: true, force: true }); }
});
