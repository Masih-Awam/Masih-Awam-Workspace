import assert from "node:assert/strict";
import { mkdtempSync, mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import {
  DEV_VERSION,
  findRunRelease,
  readReleasesFile,
  resolveVersion,
  writeGithubOutputs,
} from "../../scripts/release/resolve-version.mjs";
import { doctorExitAllowed, parseBinaryVersionOutput, validateDoctorReport } from "../../scripts/release/smoke.mjs";
import {
  compareVersions,
  formatChecksums,
  highestStableTag,
  nextPatchVersion,
  normalizeSha256,
  parseChecksumManifest,
  parseReleaseMarker,
  parseStableTag,
  planPublication,
  releaseMarker,
  renderReleaseNotes,
  verifyAssetDigests,
} from "../../scripts/release/version.mjs";

const REVISION = "c3424ad22c07c4be76284cfedc29015b65c4e5cc";

test("stable tag ordering picks highest valid semver tag and increments patch only", () => {
  assert.deepEqual(parseStableTag("v0.1.0"), { tag: "v0.1.0", version: "0.1.0", major: 0, minor: 1, patch: 0 });
  assert.equal(parseStableTag("0.1.0"), null);
  assert.equal(parseStableTag("v01.2.3"), null);
  assert.equal(parseStableTag("v0.1"), null);
  assert.equal(parseStableTag("v0.1.0-rc.1"), null);
  assert.equal(parseStableTag("latest"), null);
  assert.equal(highestStableTag(["latest", "v0.1.9", "v0.1.10", "v0.2.0-rc.1", "bad"]).tag, "v0.1.10");
  assert.ok(compareVersions(parseStableTag("v1.2.3"), parseStableTag("v1.2.4")) < 0);
  assert.equal(nextPatchVersion([]).tag, "v0.1.0");
  assert.equal(nextPatchVersion(["v0.1.0"]).tag, "v0.1.1");
  assert.equal(nextPatchVersion(["v0.1.9", "v0.1.10", "v2.0.0-rc.1", "junk"]).tag, "v0.1.11");
});

test("resolveVersion returns first patch on main, dev version elsewhere, and writes GITHUB_OUTPUT", () => {
  const mainFirst = resolveVersion({ ref: "refs/heads/main", revision: REVISION, tags: [] });
  assert.deepEqual(
    { version: mainFirst.version, tag: mainFirst.tag, publish: mainFirst.publish, isMain: mainFirst.isMain },
    { version: "0.1.0", tag: "v0.1.0", publish: "true", isMain: true },
  );
  const mainNext = resolveVersion({ ref: "refs/heads/main", revision: REVISION, tags: ["v0.1.0", "v0.1.1", "v0.2.0-beta.1"] });
  assert.equal(mainNext.version, "0.1.2");
  assert.equal(mainNext.tag, "v0.1.2");
  const dev = resolveVersion({ ref: "refs/heads/dev", revision: REVISION, tags: ["v0.9.9"] });
  assert.equal(dev.version, DEV_VERSION);
  assert.equal(dev.tag, "");
  assert.equal(dev.publish, "false");
  assert.equal(dev.isMain, false);
  assert.equal(dev.rerun, false);

  const tmp = mkdtempSync(path.join(os.tmpdir(), "mawam-release-output-"));
  try {
    const outputFile = path.join(tmp, "github-output");
    writeGithubOutputs(outputFile, { version: "0.1.2", tag: "v0.1.2", publish: "true" });
    const text = readFileSync(outputFile, "utf8");
    assert.match(text, /^version=0\.1\.2$/m);
    assert.match(text, /^tag=v0\.1\.2$/m);
    assert.match(text, /^publish=true$/m);
  } finally {
    rmSync(tmp, { recursive: true, force: true });
  }
});

test("resolveVersion pins run-ID marker releases before choosing a new patch for whole-workflow reruns", () => {
  const published = {
    id: 9,
    tag_name: "v0.1.0",
    draft: false,
    body: `release notes\n${releaseMarker("77", REVISION)}`,
  };
  const rerun = resolveVersion({
    ref: "refs/heads/main",
    revision: REVISION,
    tags: ["v0.1.0", "v0.1.1"],
    releases: [published],
    runId: "77",
  });
  assert.equal(rerun.version, "0.1.0");
  assert.equal(rerun.tag, "v0.1.0");
  assert.equal(rerun.rerun, true);

  const draft = { id: 10, tag_name: "v0.1.2", draft: true, body: releaseMarker("78", REVISION) };
  const draftResolve = resolveVersion({
    ref: "refs/heads/main",
    revision: REVISION,
    tags: ["v0.1.1"],
    releases: [draft],
    runId: "78",
  });
  assert.equal(draftResolve.version, "0.1.2");
  assert.equal(draftResolve.rerun, true);

  const otherRun = resolveVersion({
    ref: "refs/heads/main",
    revision: REVISION,
    tags: ["v0.1.0"],
    releases: [published],
    runId: "99",
  });
  assert.equal(otherRun.version, "0.1.1");
  assert.equal(otherRun.rerun, false);

  const otherRevision = resolveVersion({
    ref: "refs/heads/main",
    revision: "f".repeat(40),
    tags: ["v0.1.0"],
    releases: [published],
    runId: "77",
  });
  assert.equal(otherRevision.version, "0.1.1");
  assert.equal(otherRevision.rerun, false);

  assert.equal(
    findRunRelease([published], "77", REVISION).id,
    9,
  );
  assert.throws(
    () =>
      resolveVersion({
        ref: "refs/heads/main",
        revision: REVISION,
        tags: [],
        releases: [
          published,
          { id: 11, tag_name: "v0.1.1", draft: true, body: releaseMarker("77", REVISION) },
        ],
        runId: "77",
      }),
    /ambiguous releases/,
  );
  assert.throws(
    () =>
      resolveVersion({
        ref: "refs/heads/main",
        revision: REVISION,
        tags: [],
        releases: [{ id: 12, tag_name: "nightly", draft: true, body: releaseMarker("77", REVISION) }],
        runId: "77",
      }),
    /invalid stable tag/,
  );

  const tmp = mkdtempSync(path.join(os.tmpdir(), "mawam-release-list-"));
  try {
    const page = path.join(tmp, "releases.json");
    writeFileSync(page, JSON.stringify([[published], [draft]]));
    assert.deepEqual(readReleasesFile(page).map((release) => release.id), [9, 10]);
  } finally {
    rmSync(tmp, { recursive: true, force: true });
  }
});


test("checksum manifests are real, sorted SHA-256 digests and reject placeholders or malformed entries", () => {
  const a = "a".repeat(64);
  const b = "b".repeat(64);
  const text = formatChecksums([
    { name: "mawam-cli-linux-amd64", sha256: a },
    { name: "mawam-cli-windows-amd64.exe", sha256: b.toUpperCase() },
  ]);
  assert.equal(text, `${a}  mawam-cli-linux-amd64\n${b}  mawam-cli-windows-amd64.exe\n`);
  const parsed = parseChecksumManifest(text);
  assert.equal(parsed.get("mawam-cli-linux-amd64"), a);
  assert.equal(parsed.get("mawam-cli-windows-amd64.exe"), b);
  assert.equal(normalizeSha256("0".repeat(64)), null);
  assert.equal(normalizeSha256(a.toUpperCase()), a);
  assert.throws(() => parseChecksumManifest(`${"0".repeat(64)}  mawam-cli-linux-amd64\n`), /placeholder/);
  assert.throws(() => parseChecksumManifest("not-a-checksum\n"), /malformed/);
  assert.throws(() => parseChecksumManifest(`${a}  same\n${a}  same\n`), /duplicate/);
  assert.throws(() => formatChecksums([{ name: "mawam-cli-linux-amd64", sha256: "0".repeat(64) }]), /invalid sha256/);

  const ok = verifyAssetDigests(
    [{ name: "one", sha256: a }],
    [{ name: "one", sha256: a }],
  );
  assert.equal(ok.ok, true);
  const bad = verifyAssetDigests(
    [{ name: "one", sha256: a }],
    [{ name: "one", sha256: b }, { name: "extra", sha256: b }],
  );
  assert.equal(bad.ok, false);
  assert.ok(bad.errors.some((error) => error.includes("mismatch")));
  assert.ok(bad.errors.some((error) => error.includes("unexpected")));
});


test("release notes embed the run marker, version, exact SHA, and per-asset checksums", () => {
  const assets = [
    { name: "mawam-cli-linux-amd64", sha256: "a".repeat(64) },
    { name: "mawam-cli-windows-amd64.exe", sha256: "b".repeat(64) },
    { name: "mawam-cli-macos-amd64", sha256: "c".repeat(64) },
    { name: "mawam-desktop-linux-amd64.AppImage", sha256: "d".repeat(64) },
    { name: "mawam-desktop-windows-amd64-setup.exe", sha256: "e".repeat(64) },
    { name: "mawam-desktop-macos-amd64.dmg", sha256: "f".repeat(64) },
  ];
  const marker = releaseMarker("4242", REVISION);
  assert.equal(marker, `<!-- mawam-release run=4242 revision=${REVISION} -->`);
  assert.deepEqual(parseReleaseMarker(`notes\n${marker}\nmore`), { runId: "4242", revision: REVISION });
  assert.equal(parseReleaseMarker("no marker"), null);
  const notes = renderReleaseNotes({ tag: "v0.1.1", version: "0.1.1", revision: REVISION, assets, runId: "4242" });
  assert.ok(notes.includes("v0.1.1"));
  assert.ok(notes.includes(REVISION));
  assert.ok(notes.includes(`mawam-cli-linux-amd64`));
  assert.ok(notes.includes("a".repeat(64)));
  assert.ok(notes.includes("mawam-desktop-linux-amd64.AppImage"));
  assert.ok(notes.includes("mawam-desktop-windows-amd64-setup.exe"));
  assert.ok(notes.includes("mawam-desktop-macos-amd64.dmg"));
  assert.ok(notes.includes(".\\mawam-cli-windows-amd64.exe doctor"));
  assert.ok(notes.includes(marker));
  assert.ok(notes.includes("releases/latest/download/"));
});


test("planPublication handles fresh, draft reuse, reruns, conflicts, and stale targets", () => {
  const fresh = planPublication({ tags: ["v0.1.0"], releases: [], targetVersion: "0.1.1", runId: "10", revision: REVISION });
  assert.equal(fresh.action, "publish");
  assert.deepEqual(fresh.draftsToDelete, []);

  const draftMarker = releaseMarker("10", REVISION);
  const draft = planPublication({
    tags: ["v0.1.0"],
    releases: [
      { id: 7, tag_name: "v0.1.1", draft: true, body: draftMarker },
      { id: 8, tag_name: "v0.1.1", draft: true, body: draftMarker },
    ],
    targetVersion: "0.1.1",
    runId: "10",
    revision: REVISION,
  });
  assert.equal(draft.action, "publish");
  assert.deepEqual(draft.draftsToDelete, [7, 8]);

  const foreignDraft = planPublication({
    tags: ["v0.1.0"],
    releases: [{ id: 12, tag_name: "v0.1.1", draft: true, body: "" }],
    targetVersion: "0.1.1",
    runId: "10",
    revision: REVISION,
  });
  assert.equal(foreignDraft.action, "conflict");
  assert.equal(foreignDraft.reason, "foreign-draft-exists");

  const publishedBody = `notes\n${releaseMarker("10", REVISION)}`;
  const sameRun = planPublication({
    tags: ["v0.1.0", "v0.1.1"],
    releases: [{ id: 9, tag_name: "v0.1.1", draft: false, body: publishedBody }],
    targetVersion: "0.1.1",
    runId: "10",
    revision: REVISION,
  });
  assert.equal(sameRun.action, "already-published");
  assert.equal(sameRun.release.id, 9);

  const otherRun = planPublication({
    tags: ["v0.1.0", "v0.1.1"],
    releases: [{ id: 9, tag_name: "v0.1.1", draft: false, body: publishedBody }],
    targetVersion: "0.1.1",
    runId: "11",
    revision: REVISION,
  });
  assert.equal(otherRun.action, "conflict");
  assert.equal(otherRun.reason, "target-already-published");

  const tagOnly = planPublication({ tags: ["v0.1.0", "v0.1.1"], releases: [], targetVersion: "0.1.1", runId: "10", revision: REVISION });
  assert.equal(tagOnly.action, "conflict");
  assert.equal(tagOnly.reason, "tag-already-exists");

  const stale = planPublication({ tags: ["v0.1.0", "v0.1.2"], releases: [], targetVersion: "0.1.1", runId: "10", revision: REVISION });
  assert.equal(stale.action, "conflict");
  assert.equal(stale.reason, "stale-target-version");

  const markerMismatch = planPublication({
    tags: ["v0.1.0", "v0.1.1"],
    releases: [{ id: 9, tag_name: "v0.1.0", draft: false, body: publishedBody }],
    targetVersion: "0.1.1",
    runId: "10",
    revision: REVISION,
  });
  assert.equal(markerMismatch.action, "conflict");
  assert.equal(markerMismatch.reason, "run-marker-version-mismatch");

  assert.equal(planPublication({ tags: [], releases: [], targetVersion: "nope", runId: "1", revision: REVISION }).reason, "invalid-target-version");
});


test("smoke helpers validate version output, doctor reports, and Windows degraded-sandbox exit", () => {
  assert.deepEqual(parseBinaryVersionOutput("mawam 0.1.0 (commit abc123)\n"), { version: "0.1.0", revision: "abc123" });
  assert.equal(parseBinaryVersionOutput("mawam abc123\n"), null);
  const report = { version: "0.1.0", revision: REVISION, os: "windows", arch: "amd64", embeddedWebUI: true, strictReady: false };
  assert.deepEqual(validateDoctorReport(report, { version: "0.1.0", revision: REVISION, goos: "windows", platform: "win32" }), []);
  assert.equal(doctorExitAllowed({ platform: "win32", exitCode: 1, report }), true);
  assert.equal(doctorExitAllowed({ platform: "linux", exitCode: 1, report }), false);
  assert.equal(doctorExitAllowed({ platform: "win32", exitCode: 1, report: { ...report, strictReady: true } }), false);
  assert.equal(doctorExitAllowed({ platform: "win32", exitCode: 1, report, requireStrict: true }), false);
  assert.ok(
    validateDoctorReport(report, { version: "0.1.0", revision: REVISION, goos: "windows", platform: "win32", requireStrict: true })
      .some((error) => error.includes("strictReady")),
  );
  const bad = validateDoctorReport(
    { ...report, os: "linux", arch: "arm64", embeddedWebUI: false, version: "0.0.0" },
    { version: "0.1.0", revision: REVISION, goos: "linux", platform: "linux" },
  );
  assert.ok(bad.some((error) => error.includes("version")));
  assert.ok(bad.some((error) => error.includes("arm64")));
  assert.ok(bad.some((error) => error.includes("embeddedWebUI")));
  assert.ok(bad.some((error) => error.includes("strictReady")));
});

