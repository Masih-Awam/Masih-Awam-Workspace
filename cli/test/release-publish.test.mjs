import assert from "node:assert/strict";
import { mkdtempSync, mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import {
  CHECKSUMS_ASSET,
  EXPECTED_ASSETS,
  LEGACY_CLI_ASSETS,
  buildChecksumsAsset,
  collectLocalAssets,
  parseArgs as parsePublishArgs,
  publishRelease,
  validateAssetEnvelope,
  validateReleaseAssetNames,
  verifyPublishedRelease,
} from "../../scripts/release/publish.mjs";
import { resolveVersion } from "../../scripts/release/resolve-version.mjs";
import { nextPatchVersion, releaseMarker, sha256Buffer } from "../../scripts/release/version.mjs";

const REVISION = "c3424ad22c07c4be76284cfedc29015b65c4e5cc";

function syntheticAsset(name, prefix = "binary") {
  const tail = Buffer.from(`${prefix}:${name}`, "utf8");
  if (name.endsWith(".dmg")) {
    const buf = Buffer.alloc(1200 + tail.length, 0);
    buf.write("koly", buf.length - 512, "ascii");
    tail.copy(buf, 16);
    return buf;
  }
  if (name.endsWith(".exe")) {
    const buf = Buffer.alloc(256 + tail.length, 0);
    buf[0] = 0x4d;
    buf[1] = 0x5a;
    buf.writeUInt32LE(0x80, 0x3c);
    buf.write("PE\0\0", 0x80, "ascii");
    buf.writeUInt16LE(0x8664, 0x84);
    tail.copy(buf, 200);
    return buf;
  }
  if (name === "mawam-cli-macos-amd64" || name === "mawam_darwin_amd64") {
    const buf = Buffer.alloc(128 + tail.length, 0);
    buf.writeUInt32LE(0xfeedfacf, 0);
    buf.writeUInt32LE(0x01000007, 4);
    tail.copy(buf, 64);
    return buf;
  }
  const buf = Buffer.alloc(128 + tail.length, 0);
  buf[0] = 0x7f;
  buf[1] = 0x45;
  buf[2] = 0x4c;
  buf[3] = 0x46;
  buf[4] = 2;
  buf[5] = 1;
  buf.writeUInt16LE(0x3e, 18);
  if (name.endsWith(".AppImage")) buf.write("AI\x02", 8, "ascii");
  tail.copy(buf, 64);
  return buf;
}

function writeAssets(dir, prefix = "binary") {
  mkdirSync(dir, { recursive: true });
  for (const name of EXPECTED_ASSETS) writeFileSync(path.join(dir, name), syntheticAsset(name, prefix));
}

function publicRelease(release) {
  return {
    id: release.id,
    tag_name: release.tag_name,
    target_commitish: release.target_commitish,
    name: release.name,
    body: release.body,
    draft: release.draft,
    prerelease: release.prerelease,
    immutable: release.draft ? false : true,
    html_url: release.html_url,
    upload_url: release.upload_url,
    assets: [...release.assets.entries()].map(([name, asset]) => ({
      name,
      url: asset.url,
      size: asset.size,
    })),
  };
}

function createFakeApi({
  initialTags = [],
  failUploadAt = null,
  tamperAsset = null,
  throwAfterPublish = false,
  failLatestAfterPublishCount = 0,
  immutableReleasesEnabled = true,
  immutablePolicyStatus = 200,
  createTagOnUpload = null,
} = {}) {
  let nextReleaseId = 1;
  const state = {
    tags: new Set(initialTags),
    tagCommits: new Map(),
    releases: new Map(),
    latestId: null,
    failUploadAt,
    tamperAsset,
    throwAfterPublish,
    failLatestAfterPublishCount,
    immutableReleasesEnabled,
    immutablePolicyStatus,
    createTagOnUpload,
    uploadAttempts: 0,
    calls: { listTags: 0, listReleases: 0, deleteRelease: 0, createDraft: 0, upload: 0, publish: 0, download: 0, latest: 0 },
  };

  const api = {
    state,
    async listTags() {
      state.calls.listTags += 1;
      return [...state.tags];
    },
    async listReleases() {
      state.calls.listReleases += 1;
      return [...state.releases.values()].map(publicRelease);
    },
    async getRelease(id) {
      const release = state.releases.get(id);
      if (!release) throw new Error(`missing release ${id}`);
      return publicRelease(release);
    },
    async deleteRelease(id) {
      state.calls.deleteRelease += 1;
      state.releases.delete(id);
    },
    async createDraftRelease(payload) {
      state.calls.createDraft += 1;
      const id = nextReleaseId;
      nextReleaseId += 1;
      const release = {
        id,
        ...payload,
        html_url: `https://github.test/releases/${id}`,
        upload_url: `https://uploads.github.test/releases/${id}/assets{?name,label}`,
        assets: new Map(),
      };
      state.releases.set(id, release);
      return publicRelease(release);
    },
    async uploadAsset(release, name, buffer) {
      state.uploadAttempts += 1;
      if (state.failUploadAt !== null && state.uploadAttempts === state.failUploadAt) {
        throw new Error("simulated upload interruption");
      }
      const stored = state.releases.get(release.id);
      if (!stored) throw new Error("missing draft release");
      if (stored.assets.has(name)) throw new Error(`duplicate asset ${name}`);
      state.calls.upload += 1;
      stored.assets.set(name, {
        url: `https://assets.github.test/${stored.id}/${name}`,
        size: buffer.length,
        bytes: Buffer.from(buffer),
      });
      if (state.createTagOnUpload && name === state.createTagOnUpload.asset) {
        state.tags.add(state.createTagOnUpload.tag);
        state.tagCommits.set(state.createTagOnUpload.tag, state.createTagOnUpload.commit);
        state.createTagOnUpload = null;
      }
    },
    async publishRelease(id, payload) {
      state.calls.publish += 1;
      const release = state.releases.get(id);
      if (!release) throw new Error("missing release");
      Object.assign(release, {
        tag_name: payload.tag_name ?? release.tag_name,
        target_commitish: payload.target_commitish ?? release.target_commitish,
        name: payload.name ?? release.name,
        draft: payload.draft ?? release.draft,
        prerelease: payload.prerelease ?? release.prerelease,
      });
      if (!release.draft) {
        state.tags.add(release.tag_name);
        state.tagCommits.set(release.tag_name, release.target_commitish);
        if (payload.make_latest === "true") state.latestId = release.id;
      }
      if (state.throwAfterPublish) {
        state.throwAfterPublish = false;
        throw new Error("simulated lost publish response after public PATCH");
      }
      return publicRelease(release);
    },
    async downloadAsset(asset) {
      state.calls.download += 1;
      let bytes = null;
      for (const release of state.releases.values()) {
        const stored = release.assets.get(asset.name);
        if (stored && stored.url === asset.url) bytes = stored.bytes;
      }
      if (!bytes) throw new Error(`missing stored asset ${asset.name}`);
      if (state.tamperAsset === asset.name) return Buffer.concat([bytes, Buffer.from("tampered")]);
      return Buffer.from(bytes);
    },
    async getLatestRelease() {
      state.calls.latest += 1;
      if (state.calls.publish > 0 && state.failLatestAfterPublishCount > 0) {
        state.failLatestAfterPublishCount -= 1;
        throw new Error("simulated post-publication latest verification failure");
      }
      if (state.latestId === null) return null;
      const release = state.releases.get(state.latestId);
      return release ? publicRelease(release) : null;
    },
    async getImmutableReleasesPolicy(policyToken) {
      if (!policyToken) throw new Error("immutable releases policy requires a dedicated token");
      if (state.immutablePolicyStatus !== 200) {
        const err = new Error(`policy HTTP ${state.immutablePolicyStatus}`);
        err.status = state.immutablePolicyStatus;
        err.statusCode = state.immutablePolicyStatus;
        throw err;
      }
      return { enabled: state.immutableReleasesEnabled, enforced_by_owner: state.immutableReleasesEnabled };
    },
    async getTagCommit(tag) {
      return state.tagCommits.get(tag) ?? null;
    },
  };
  return api;
}

function publishOptions(assetsDir, api, overrides = {}) {
  return {
    version: "0.1.0",
    revision: REVISION,
    assetsDir,
    runId: "1001",
    ref: "refs/heads/main",
    repository: "Masih-Awam/Masih-Awam-Workspace",
    api,
    immutablePolicyToken: "policy-read-only-token",
    verifyMainHead: async () => REVISION,
    log: () => {},
    ...overrides,
  };
}

test("collectLocalAssets requires exactly the six AMD64 CLI/desktop targets and rejects ARM or extra assets", () => {
  const tmp = mkdtempSync(path.join(os.tmpdir(), "mawam-release-assets-"));
  try {
    const dir = path.join(tmp, "good");
    writeAssets(dir);
    assert.deepEqual(
      collectLocalAssets(dir).map((asset) => asset.name),
      [...EXPECTED_ASSETS].sort(),
    );
    const checksums = buildChecksumsAsset(collectLocalAssets(dir));
    assert.equal(checksums.name, CHECKSUMS_ASSET);
    assert.equal(checksums.buffer.toString("utf8").trim().split("\n").length, 6);

    assert.throws(() => validateReleaseAssetNames([...EXPECTED_ASSETS, "mawam_linux_arm64"]), /exactly/);
    assert.throws(() => validateReleaseAssetNames(EXPECTED_ASSETS.slice(1)), /exactly/);
    const armDir = path.join(tmp, "arm");
    writeAssets(armDir);
    writeFileSync(path.join(armDir, "mawam_darwin_arm64"), syntheticAsset("mawam-cli-macos-amd64"));
    assert.throws(() => collectLocalAssets(armDir), /exactly/);
  } finally {
    rmSync(tmp, { recursive: true, force: true });
  }
});

test("publishRelease creates draft, verifies uploaded bytes, publishes as latest, and handles rerun idempotently", async () => {
  const tmp = mkdtempSync(path.join(os.tmpdir(), "mawam-publish-ok-"));
  try {
    const assetsDir = path.join(tmp, "assets");
    writeAssets(assetsDir, "linux-run");
    const api = createFakeApi();
    const result = await publishRelease(publishOptions(assetsDir, api));
    assert.equal(result.action, "published");
    assert.equal(result.tag, "v0.1.0");
    assert.equal(api.state.calls.createDraft, 1);
    assert.equal(api.state.calls.upload, 7);
    assert.equal(api.state.calls.publish, 1);
    assert.ok(api.state.tags.has("v0.1.0"));
    const release = [...api.state.releases.values()][0];
    assert.equal(release.draft, false);
    assert.equal(release.target_commitish, REVISION);
    assert.equal(release.assets.size, 7);
    assert.ok(release.body.includes(releaseMarker("1001", REVISION)));
    assert.equal(api.state.latestId, release.id);

    const uploadsBefore = api.state.calls.upload;
    const createsBefore = api.state.calls.createDraft;
    const rerun = await publishRelease(publishOptions(assetsDir, api));
    assert.equal(rerun.action, "already-published");
    assert.equal(api.state.calls.upload, uploadsBefore);
    assert.equal(api.state.calls.createDraft, createsBefore);
    assert.equal(api.state.calls.publish, 1);
  } finally {
    rmSync(tmp, { recursive: true, force: true });
  }
});

test("publishRelease recovers safely from partial upload failure using a fresh draft, never publishing bad assets", async () => {
  const tmp = mkdtempSync(path.join(os.tmpdir(), "mawam-publish-partial-"));
  try {
    const assetsDir = path.join(tmp, "assets");
    writeAssets(assetsDir, "partial");
    const api = createFakeApi({ failUploadAt: 2 });
    const initialResolve = resolveVersion({
      ref: "refs/heads/main",
      revision: REVISION,
      tags: await api.listTags(),
      releases: await api.listReleases(),
      runId: "1001",
    });
    assert.equal(initialResolve.version, "0.1.0");
    const failureLogs = [];
    await assert.rejects(
      () =>
        publishRelease(
          publishOptions(assetsDir, api, {
            version: initialResolve.version,
            runId: "1001",
            log: (line) => failureLogs.push(line),
          }),
        ),
      /simulated upload interruption/,
    );
    assert.ok(failureLogs.some((line) => /remains an unpublished draft after pre-publication failure/.test(line)));
    assert.equal(api.state.calls.publish, 0);
    assert.equal(api.state.tags.has("v0.1.0"), false);
    assert.equal(api.state.latestId, null);
    const failedDraft = [...api.state.releases.values()][0];
    assert.equal(failedDraft.draft, true);
    assert.equal(failedDraft.assets.size, 1);
    assert.ok(failedDraft.body.includes(releaseMarker("1001", REVISION)));

    const createsBeforeMismatch = api.state.calls.createDraft;
    await assert.rejects(
      () => publishRelease(publishOptions(assetsDir, api, { version: "0.1.1", runId: "1001" })),
      /refusing to create another version/,
    );
    assert.equal(api.state.calls.createDraft, createsBeforeMismatch);

    const rerunResolve = resolveVersion({
      ref: "refs/heads/main",
      revision: REVISION,
      tags: await api.listTags(),
      releases: await api.listReleases(),
      runId: "1001",
    });
    assert.equal(rerunResolve.version, "0.1.0");
    assert.equal(rerunResolve.rerun, true);

    api.state.failUploadAt = null;
    const result = await publishRelease(
      publishOptions(assetsDir, api, { version: rerunResolve.version, runId: "1001" }),
    );
    assert.equal(result.action, "published");
    assert.equal(api.state.calls.deleteRelease, 1);
    assert.equal(api.state.releases.size, 1);
    const published = [...api.state.releases.values()][0];
    assert.equal(published.id !== failedDraft.id, true);
    assert.equal(published.assets.size, 7);
    assert.equal(published.draft, false);
    assert.equal(api.state.latestId, published.id);
  } finally {
    rmSync(tmp, { recursive: true, force: true });
  }
});

test("publishRelease refuses tampered upload verification, stale main, concurrent version conflicts, and wrong ref", async () => {
  const tmp = mkdtempSync(path.join(os.tmpdir(), "mawam-publish-fail-"));
  try {
    const assetsDir = path.join(tmp, "assets");
    writeAssets(assetsDir, "failure");

    const tamperedApi = createFakeApi({ tamperAsset: "mawam-cli-macos-amd64" });
    await assert.rejects(() => publishRelease(publishOptions(assetsDir, tamperedApi)), /checksum mismatch/);
    assert.equal(tamperedApi.state.calls.publish, 0);
    assert.equal(tamperedApi.state.tags.size, 0);
    assert.equal([...tamperedApi.state.releases.values()][0].draft, true);

    const staleApi = createFakeApi();
    await assert.rejects(
      () => publishRelease(publishOptions(assetsDir, staleApi, { verifyMainHead: async () => "a".repeat(40) })),
      /stale main publication/,
    );
    assert.equal(staleApi.state.calls.createDraft, 0);

    const refApi = createFakeApi();
    await assert.rejects(
      () => publishRelease(publishOptions(assetsDir, refApi, { ref: "refs/heads/dev" })),
      /refusing to publish/,
    );
    assert.equal(refApi.state.calls.createDraft, 0);

    const conflictApi = createFakeApi({ initialTags: ["v0.1.0", "v0.1.1"] });
    await assert.rejects(() => publishRelease(publishOptions(assetsDir, conflictApi)), /cannot be published/);
    assert.equal(conflictApi.state.calls.createDraft, 0);

    const missingDir = path.join(tmp, "missing");
    await assert.rejects(() => publishRelease(publishOptions(missingDir, createFakeApi())), /ENOENT/);
  } finally {
    rmSync(tmp, { recursive: true, force: true });
  }
});

test("subsequent successful fresh dispatch publishes next patch and keeps older release immutable", async () => {
  const tmp = mkdtempSync(path.join(os.tmpdir(), "mawam-publish-next-"));
  try {
    const firstDir = path.join(tmp, "v010");
    const secondDir = path.join(tmp, "v011");
    writeAssets(firstDir, "first");
    writeAssets(secondDir, "second");
    const api = createFakeApi();
    await publishRelease(publishOptions(firstDir, api));
    const firstRelease = [...api.state.releases.values()][0];
    const firstSnapshot = JSON.stringify(publicRelease(firstRelease));

    assert.equal(nextPatchVersion([...api.state.tags]).version, "0.1.1");
    const result = await publishRelease(
      publishOptions(secondDir, api, { version: "0.1.1", runId: "1002" }),
    );
    assert.equal(result.tag, "v0.1.1");
    assert.equal(api.state.releases.size, 2);
    assert.equal(JSON.stringify(publicRelease(api.state.releases.get(firstRelease.id))), firstSnapshot);
    assert.equal(api.state.latestId, result.releaseId);
    assert.ok(api.state.releases.get(result.releaseId).assets.get("mawam-cli-linux-amd64").bytes.toString("latin1").includes("second:mawam-cli-linux-amd64"));
  } finally {
    rmSync(tmp, { recursive: true, force: true });
  }
});

test("publishRelease rechecks main immediately before public PATCH and leaves only a draft on late drift", async () => {
  const tmp = mkdtempSync(path.join(os.tmpdir(), "mawam-publish-late-main-"));
  try {
    const assetsDir = path.join(tmp, "assets");
    writeAssets(assetsDir, "late-main");
    const api = createFakeApi();
    const logs = [];
    let mainChecks = 0;
    await assert.rejects(
      () =>
        publishRelease(
          publishOptions(assetsDir, api, {
            verifyMainHead: async () => {
              mainChecks += 1;
              return mainChecks === 1 ? REVISION : "9".repeat(40);
            },
            log: (line) => logs.push(line),
          }),
        ),
      /stale main publication \(immediately before publication\)/,
    );
    assert.equal(mainChecks, 2);
    assert.equal(api.state.calls.createDraft, 1);
    assert.equal(api.state.calls.upload, 7);
    assert.equal(api.state.calls.publish, 0);
    assert.equal(api.state.tags.size, 0);
    assert.equal(api.state.latestId, null);
    const draft = [...api.state.releases.values()][0];
    assert.equal(draft.draft, true);
    assert.equal(draft.assets.size, 7);
    assert.ok(logs.some((line) => /remains an unpublished draft after pre-publication failure/.test(line)));
  } finally {
    rmSync(tmp, { recursive: true, force: true });
  }
});

test("publishRelease distinguishes public publication after PATCH failure and verification failure", async () => {
  const tmp = mkdtempSync(path.join(os.tmpdir(), "mawam-publish-public-failure-"));
  try {
    const assetsDir = path.join(tmp, "assets");
    writeAssets(assetsDir, "public-failure");

    const verifyFailureApi = createFakeApi({ failLatestAfterPublishCount: 1 });
    const verifyLogs = [];
    await assert.rejects(
      () =>
        publishRelease(
          publishOptions(assetsDir, verifyFailureApi, { log: (line) => verifyLogs.push(line) }),
        ),
      /release v0\.1\.0 is public but post-publication verification failed/,
    );
    const publicAfterVerifyFailure = [...verifyFailureApi.state.releases.values()][0];
    assert.equal(publicAfterVerifyFailure.draft, false);
    assert.equal(verifyFailureApi.state.calls.publish, 1);
    assert.ok(verifyFailureApi.state.tags.has("v0.1.0"));
    assert.equal(verifyFailureApi.state.latestId, publicAfterVerifyFailure.id);
    assert.ok(verifyLogs.some((line) => /is PUBLIC but post-publication verification failed/.test(line)));
    assert.equal(verifyLogs.some((line) => /remains an unpublished draft/.test(line)), false);

    const snapshotAfterFailure = JSON.stringify(publicRelease(verifyFailureApi.state.releases.get(publicAfterVerifyFailure.id)));
    const callsBeforeRetry = { ...verifyFailureApi.state.calls };
    const reconciledRetry = await publishRelease(publishOptions(assetsDir, verifyFailureApi));
    assert.equal(reconciledRetry.action, "already-published");
    assert.equal(verifyFailureApi.state.calls.createDraft, callsBeforeRetry.createDraft);
    assert.equal(verifyFailureApi.state.calls.publish, callsBeforeRetry.publish);
    assert.equal(verifyFailureApi.state.latestId, publicAfterVerifyFailure.id);
    assert.equal(
      JSON.stringify(publicRelease(verifyFailureApi.state.releases.get(publicAfterVerifyFailure.id))),
      snapshotAfterFailure,
    );

    const lostResponseApi = createFakeApi({ throwAfterPublish: true });
    const lostResponseLogs = [];
    const reconciled = await publishRelease(
      publishOptions(assetsDir, lostResponseApi, { log: (line) => lostResponseLogs.push(line) }),
    );
    assert.equal(reconciled.action, "published");
    assert.equal(reconciled.reconciled, true);
    assert.equal(lostResponseApi.state.calls.publish, 1);
    assert.equal(lostResponseApi.state.calls.createDraft, 1);
    assert.equal(lostResponseApi.state.releases.size, 1);
    assert.equal([...lostResponseApi.state.releases.values()][0].draft, false);
    assert.ok(lostResponseLogs.some((line) => /reconciliation confirmed the public release is valid/.test(line)));
    assert.equal(lostResponseLogs.some((line) => /remains an unpublished draft/.test(line)), false);

    const rerunAfterLostResponse = await publishRelease(publishOptions(assetsDir, lostResponseApi));
    assert.equal(rerunAfterLostResponse.action, "already-published");
    assert.equal(lostResponseApi.state.calls.publish, 1);
    assert.equal(lostResponseApi.state.releases.size, 1);
  } finally {
    rmSync(tmp, { recursive: true, force: true });
  }
});

test("whole-workflow reruns resolve the original version and never requeue a patch or move latest backward", async () => {
  const tmp = mkdtempSync(path.join(os.tmpdir(), "mawam-publish-rerun-"));
  try {
    const firstDir = path.join(tmp, "v010");
    const secondDir = path.join(tmp, "v011");
    writeAssets(firstDir, "first");
    writeAssets(secondDir, "second");
    const api = createFakeApi();
    const resolveFor = async (runId) =>
      resolveVersion({
        ref: "refs/heads/main",
        revision: REVISION,
        tags: await api.listTags(),
        releases: await api.listReleases(),
        runId,
      });

    const firstResolve = await resolveFor("1001");
    assert.equal(firstResolve.version, "0.1.0");
    assert.equal(firstResolve.rerun, false);
    const firstPublish = await publishRelease(
      publishOptions(firstDir, api, { version: firstResolve.version, runId: "1001" }),
    );
    assert.equal(firstPublish.tag, "v0.1.0");
    const releaseOne = api.state.releases.get(firstPublish.releaseId);
    const releaseOneSnapshot = JSON.stringify(publicRelease(releaseOne));

    const sameRunRerunResolve = await resolveFor("1001");
    assert.equal(sameRunRerunResolve.version, "0.1.0");
    assert.equal(sameRunRerunResolve.rerun, true);
    const countsBeforeSameRerun = { ...api.state.calls };
    const sameRunRerun = await publishRelease(
      publishOptions(firstDir, api, { version: sameRunRerunResolve.version, runId: "1001" }),
    );
    assert.equal(sameRunRerun.action, "already-published");
    assert.equal(api.state.calls.createDraft, countsBeforeSameRerun.createDraft);
    assert.equal(api.state.calls.upload, countsBeforeSameRerun.upload);
    assert.equal(api.state.calls.publish, countsBeforeSameRerun.publish);
    assert.equal(api.state.releases.size, 1);
    assert.equal(api.state.latestId, firstPublish.releaseId);
    assert.equal(JSON.stringify(publicRelease(api.state.releases.get(releaseOne.id))), releaseOneSnapshot);

    const freshResolve = await resolveFor("1002");
    assert.equal(freshResolve.version, "0.1.1");
    assert.equal(freshResolve.rerun, false);
    const secondPublish = await publishRelease(
      publishOptions(secondDir, api, { version: freshResolve.version, runId: "1002" }),
    );
    assert.equal(secondPublish.tag, "v0.1.1");
    assert.equal(api.state.latestId, secondPublish.releaseId);

    const oldRunResolve = await resolveFor("1001");
    assert.equal(oldRunResolve.version, "0.1.0");
    assert.equal(oldRunResolve.rerun, true);
    const countsBeforeOldRerun = { ...api.state.calls };
    const oldRunRerun = await publishRelease(
      publishOptions(firstDir, api, {
        version: oldRunResolve.version,
        runId: "1001",
        verifyMainHead: async () => "d".repeat(40),
      }),
    );
    assert.equal(oldRunRerun.action, "already-published");
    assert.equal(api.state.calls.createDraft, countsBeforeOldRerun.createDraft);
    assert.equal(api.state.calls.publish, countsBeforeOldRerun.publish);
    assert.equal(api.state.latestId, secondPublish.releaseId);
    assert.equal(JSON.stringify(publicRelease(api.state.releases.get(releaseOne.id))), releaseOneSnapshot);
  } finally {
    rmSync(tmp, { recursive: true, force: true });
  }
});

test("publish CLI argument parser rejects malformed flags", () => {
  assert.deepEqual(parsePublishArgs(["--version", "0.1.0", "--revision", REVISION]), { version: "0.1.0", revision: REVISION });
  assert.throws(() => parsePublishArgs(["version", "0.1.0"]), /unexpected argument/);
  assert.throws(() => parsePublishArgs(["--version"]), /missing value/);
  assert.throws(() => parsePublishArgs(["--version", "--revision"]), /missing value/);
});


test("validateAssetEnvelope rejects architecture and format spoofing for all six assets", () => {
  for (const name of EXPECTED_ASSETS) {
    assert.doesNotThrow(() => validateAssetEnvelope(name, syntheticAsset(name, "ok")));
    assert.throws(() => validateAssetEnvelope(name, Buffer.alloc(0)), /empty/);
    const bad = Buffer.from(syntheticAsset(name, "bad"));
    if (name.endsWith(".dmg")) bad.write("nope", bad.length - 512, "ascii");
    else bad[0] = 0;
    assert.throws(() => validateAssetEnvelope(name, bad));
  }
  const appImage = syntheticAsset("mawam-desktop-linux-amd64.AppImage", "x");
  appImage.writeUInt16LE(0xb7, 18);
  assert.throws(() => validateAssetEnvelope("mawam-desktop-linux-amd64.AppImage", appImage), /x86-64/);
  const dmg = syntheticAsset("mawam-desktop-macos-amd64.dmg", "x");
  dmg.write("nope", dmg.length - 512, "ascii");
  assert.throws(() => validateAssetEnvelope("mawam-desktop-macos-amd64.dmg", dmg), /UDIF/);
  const setupExe = syntheticAsset("mawam-desktop-windows-amd64-setup.exe", "x");
  setupExe.writeUInt16LE(0x014c, setupExe.readUInt32LE(0x3c) + 4);
  assert.doesNotThrow(() => validateAssetEnvelope("mawam-desktop-windows-amd64-setup.exe", setupExe));
  setupExe.writeUInt16LE(0xaa64, setupExe.readUInt32LE(0x3c) + 4);
  assert.throws(() => validateAssetEnvelope("mawam-desktop-windows-amd64-setup.exe", setupExe), /AMD64/);
  const cliExe = syntheticAsset("mawam-cli-windows-amd64.exe", "x");
  cliExe.writeUInt16LE(0x014c, cliExe.readUInt32LE(0x3c) + 4);
  assert.throws(() => validateAssetEnvelope("mawam-cli-windows-amd64.exe", cliExe), /AMD64/);
  cliExe.writeUInt16LE(0xaa64, cliExe.readUInt32LE(0x3c) + 4);
  assert.throws(() => validateAssetEnvelope("mawam-cli-windows-amd64.exe", cliExe), /AMD64/);
});

test("published release verification keeps legacy v0.1.0 three-asset compatibility but requires six assets for new releases", async () => {
  const makeRelease = async (version, assetNames, { legacyBody = false, immutable = true } = {}) => {
    const contents = new Map();
    for (const name of assetNames) {
      if (name === CHECKSUMS_ASSET) continue;
      contents.set(name, syntheticAsset(name, "published"));
    }
    const checksums = buildChecksumsAsset(assetNames.filter((name) => name !== CHECKSUMS_ASSET).map((name) => ({ name, sha256: sha256Buffer(contents.get(name)) })));
    contents.set(CHECKSUMS_ASSET, checksums.buffer);
    const release = {
      id: 1,
      tag_name: `v${version}`,
      draft: false,
      prerelease: false,
      immutable,
      target_commitish: REVISION,
      body: legacyBody
        ? `Native Go \`mawam\` CLI release for AMD64 (x64). First release is \`v0.1.0\`.

${releaseMarker("7", REVISION)}`
        : releaseMarker("7", REVISION),
      html_url: "https://github.test/releases/1",
      upload_url: "https://uploads.github.test/1",
      assets: [...contents.entries()].map(([name, bytes]) => ({ name, url: `https://assets.github.test/1/${name}`, size: bytes.length })),
    };
    const api = {
      async downloadAsset(asset) { return contents.get(asset.name); },
      async getLatestRelease() { return release; },
      async getTagCommit() { return REVISION; },
    };
    return { api, release };
  };
  const legacy = await makeRelease("0.1.0", [...LEGACY_CLI_ASSETS, CHECKSUMS_ASSET], { legacyBody: true });
  await assert.doesNotReject(() => verifyPublishedRelease({ api: legacy.api, release: legacy.release, expectedVersion: "0.1.0", revision: REVISION }));
  const newStyleThreeAssets = await makeRelease("0.1.0", [...LEGACY_CLI_ASSETS, CHECKSUMS_ASSET]);
  await assert.rejects(
    () => verifyPublishedRelease({ api: newStyleThreeAssets.api, release: newStyleThreeAssets.release, expectedVersion: "0.1.0", revision: REVISION }),
    /assets mismatch/,
  );
  const missingDesktop = await makeRelease("0.1.1", [...LEGACY_CLI_ASSETS, CHECKSUMS_ASSET]);
  await assert.rejects(
    () => verifyPublishedRelease({ api: missingDesktop.api, release: missingDesktop.release, expectedVersion: "0.1.1", revision: REVISION }),
    /assets mismatch/,
  );
  const complete = await makeRelease("0.1.1", [...EXPECTED_ASSETS, CHECKSUMS_ASSET]);
  await assert.doesNotReject(() => verifyPublishedRelease({ api: complete.api, release: complete.release, expectedVersion: "0.1.1", revision: REVISION }));
  const firstComplete = await makeRelease("0.1.0", [...EXPECTED_ASSETS, CHECKSUMS_ASSET]);
  await assert.doesNotReject(() => verifyPublishedRelease({ api: firstComplete.api, release: firstComplete.release, expectedVersion: "0.1.0", revision: REVISION }));
  const mutableRelease = await makeRelease("0.1.2", [...EXPECTED_ASSETS, CHECKSUMS_ASSET], { immutable: false });
  await assert.rejects(
    () => verifyPublishedRelease({ api: mutableRelease.api, release: mutableRelease.release, expectedVersion: "0.1.2", revision: REVISION }),
    /not immutable/,
  );
});

test("publishRelease fails closed when repository immutable releases are disabled", async () => {
  const tmp = mkdtempSync(path.join(os.tmpdir(), "mawam-immutable-policy-"));
  try {
    writeAssets(tmp);
    const api = createFakeApi({ immutableReleasesEnabled: false });
    await assert.rejects(
      () => publishRelease(publishOptions(tmp, api)),
      /immutable releases are disabled/i,
    );
    assert.equal(api.state.calls.createDraft, 0);
    assert.equal(api.state.tags.size, 0);
  } finally {
    rmSync(tmp, { recursive: true, force: true });
  }
});

test("publishRelease aborts before PATCH when the target tag appears concurrently at another commit", async () => {
  const tmp = mkdtempSync(path.join(os.tmpdir(), "mawam-tag-race-"));
  try {
    writeAssets(tmp);
    const api = createFakeApi({
      createTagOnUpload: { asset: CHECKSUMS_ASSET, tag: "v0.1.0", commit: "f".repeat(40) },
    });
    await assert.rejects(
      () => publishRelease(publishOptions(tmp, api)),
      /created concurrently at another commit/,
    );
    assert.equal(api.state.calls.publish, 0);
    const draft = [...api.state.releases.values()][0];
    assert.equal(draft.draft, true);
    assert.equal(api.state.tagCommits.get("v0.1.0"), "f".repeat(40));
  } finally {
    rmSync(tmp, { recursive: true, force: true });
  }
});

test("planPublication never deletes foreign drafts without this run marker", async () => {
  const api = createFakeApi();
  const foreign = await api.createDraftRelease({ tag_name: "v0.1.0", target_commitish: REVISION, name: "v0.1.0", body: "someone else's draft", draft: true, prerelease: false });
  const tmp = mkdtempSync(path.join(os.tmpdir(), "mawam-foreign-draft-"));
  try {
    writeAssets(tmp);
    await assert.rejects(
      () => publishRelease(publishOptions(tmp, api, { runId: "9001" })),
      /cannot be published/,
    );
    assert.equal(api.state.calls.deleteRelease, 0);
    assert.ok(api.state.releases.has(foreign.id), "foreign draft must be preserved");
    assert.equal(api.state.calls.createDraft, 1);
  } finally {
    rmSync(tmp, { recursive: true, force: true });
  }
});

test("publishRelease fails closed without read-only immutable policy preflight token", async () => {
  const tmp = mkdtempSync(path.join(os.tmpdir(), "mawam-policy-confirm-"));
  try {
    writeAssets(tmp);
    const api = createFakeApi();
    await assert.rejects(
      () => publishRelease(publishOptions(tmp, api, { immutablePolicyToken: "" })),
      /immutable releases preflight blocked/i,
    );
    assert.equal(api.state.calls.createDraft, 0);
    assert.equal(api.state.calls.publish, 0);
  } finally {
    rmSync(tmp, { recursive: true, force: true });
  }
});

test("immutable policy preflight reports 403/404 permission and disabled semantics", async () => {
  for (const [status, pattern] of [[403, /403/], [404, /404/], [401, /401/]]) {
    const tmp = mkdtempSync(path.join(os.tmpdir(), `mawam-policy-${status}-`));
    try {
      writeAssets(tmp);
      const api = createFakeApi({ immutablePolicyStatus: status });
      await assert.rejects(
        () => publishRelease(publishOptions(tmp, api)),
        pattern,
      );
      assert.equal(api.state.calls.createDraft, 0);
    } finally {
      rmSync(tmp, { recursive: true, force: true });
    }
  }
});

test("publishRelease refuses a prepared checksum subject that differs from local asset digests", async () => {
  const tmp = mkdtempSync(path.join(os.tmpdir(), "mawam-checksum-mismatch-"));
  try {
    writeAssets(tmp);
    const checksumsFile = path.join(path.dirname(tmp), `${path.basename(tmp)}-checksums.txt`);
    writeFileSync(checksumsFile, `${"0".repeat(64)}  mawam-cli-linux-amd64\n`);
    try {
    const api = createFakeApi();
    await assert.rejects(
      () => publishRelease(publishOptions(tmp, api, { checksumsFile })),
      /prepared checksums subject/i,
    );
    assert.equal(api.state.calls.createDraft, 0);
    assert.equal(api.state.calls.upload, 0);
    } finally {
      rmSync(checksumsFile, { force: true });
    }
  } finally {
    rmSync(tmp, { recursive: true, force: true });
  }
});
