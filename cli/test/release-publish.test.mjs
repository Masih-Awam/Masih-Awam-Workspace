import assert from "node:assert/strict";
import { mkdtempSync, mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import {
  CHECKSUMS_ASSET,
  EXPECTED_ASSETS,
  buildChecksumsAsset,
  collectLocalAssets,
  parseArgs as parsePublishArgs,
  publishRelease,
  validateReleaseAssetNames,
} from "../../scripts/release/publish.mjs";
import { resolveVersion } from "../../scripts/release/resolve-version.mjs";
import { nextPatchVersion, releaseMarker } from "../../scripts/release/version.mjs";

const REVISION = "c3424ad22c07c4be76284cfedc29015b65c4e5cc";

function writeAssets(dir, prefix = "binary") {
  mkdirSync(dir, { recursive: true });
  for (const name of EXPECTED_ASSETS) writeFileSync(path.join(dir, name), `${prefix}:${name}`);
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
    html_url: release.html_url,
    upload_url: release.upload_url,
    assets: [...release.assets.entries()].map(([name, asset]) => ({
      name,
      url: asset.url,
      size: asset.size,
    })),
  };
}

function createFakeApi({ initialTags = [], failUploadAt = null, tamperAsset = null } = {}) {
  let nextReleaseId = 1;
  const state = {
    tags: new Set(initialTags),
    tagCommits: new Map(),
    releases: new Map(),
    latestId: null,
    failUploadAt,
    tamperAsset,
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
      if (state.latestId === null) return null;
      const release = state.releases.get(state.latestId);
      return release ? publicRelease(release) : null;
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
    verifyMainHead: async () => REVISION,
    log: () => {},
    ...overrides,
  };
}

test("collectLocalAssets requires exactly the three AMD64 targets and rejects ARM or extra assets", () => {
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
    assert.equal(checksums.buffer.toString("utf8").trim().split("\n").length, 3);

    assert.throws(() => validateReleaseAssetNames([...EXPECTED_ASSETS, "mawam_linux_arm64"]), /exactly/);
    assert.throws(() => validateReleaseAssetNames(EXPECTED_ASSETS.slice(1)), /exactly/);
    const armDir = path.join(tmp, "arm");
    writeAssets(armDir);
    writeFileSync(path.join(armDir, "mawam_darwin_arm64"), "arm");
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
    assert.equal(api.state.calls.upload, 4);
    assert.equal(api.state.calls.publish, 1);
    assert.ok(api.state.tags.has("v0.1.0"));
    const release = [...api.state.releases.values()][0];
    assert.equal(release.draft, false);
    assert.equal(release.target_commitish, REVISION);
    assert.equal(release.assets.size, 4);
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
    await assert.rejects(
      () => publishRelease(publishOptions(assetsDir, api, { version: initialResolve.version, runId: "1001" })),
      /simulated upload interruption/,
    );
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
    assert.equal(published.assets.size, 4);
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

    const tamperedApi = createFakeApi({ tamperAsset: "mawam_darwin_amd64" });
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
    assert.equal(api.state.releases.get(result.releaseId).assets.get("mawam_linux_amd64").bytes.toString(), "second:mawam_linux_amd64");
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
      publishOptions(firstDir, api, { version: oldRunResolve.version, runId: "1001" }),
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
