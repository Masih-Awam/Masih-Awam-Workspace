#!/usr/bin/env node
import { spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import { readdirSync, readFileSync, statSync } from "node:fs";
import path from "node:path";
import process from "node:process";
import { fileURLToPath } from "node:url";
import {
  compareVersions,
  formatChecksums,
  parseChecksumManifest,
  parseStableTag,
  planPublication,
  renderReleaseNotes,
  sha256Buffer,
  verifyAssetDigests,
} from "./version.mjs";

export const RAW_CLI_ASSETS = [
  "mawam-cli-linux-amd64",
  "mawam-cli-macos-amd64",
  "mawam-cli-windows-amd64.exe",
];
export const DESKTOP_ASSETS = [
  "mawam-desktop-linux-amd64.AppImage",
  "mawam-desktop-macos-amd64.dmg",
  "mawam-desktop-windows-amd64-setup.exe",
];
export const EXPECTED_ASSETS = [
  "mawam-cli-linux-amd64",
  "mawam-cli-macos-amd64",
  "mawam-cli-windows-amd64.exe",
  "mawam-desktop-linux-amd64.AppImage",
  "mawam-desktop-macos-amd64.dmg",
  "mawam-desktop-windows-amd64-setup.exe",
];
// Historical v0.1.0 CLI-only asset names (kept solely to verify immutable v0.1.0).
export const LEGACY_CLI_ASSETS = ["mawam_darwin_amd64", "mawam_linux_amd64", "mawam_windows_amd64.exe"];
export const CHECKSUMS_ASSET = "checksums.txt";
export const MAIN_REF = "refs/heads/main";
// Actual historical v0.1.0 release notes (published before desktop assets existed)
// used this CLI-only body. New release notes always say "native Wails v3 desktop packages".
const LEGACY_CLI_RELEASE_PHRASE = "Native Go `mawam` CLI release for AMD64 (x64).";
const NEW_DESKTOP_RELEASE_PHRASE = "native Wails v3 desktop packages";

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

export function validateReleaseAssetNames(names) {
  const sortedActual = [...names].sort();
  const sortedExpected = [...EXPECTED_ASSETS].sort();
  if (JSON.stringify(sortedActual) !== JSON.stringify(sortedExpected)) {
    throw new Error(
      `release assets must be exactly ${sortedExpected.join(", ")}; found ${sortedActual.join(", ") || "(none)"}`,
    );
  }
}

function peMachine(bytes) {
  if (bytes.length < 64 || bytes[0] !== 0x4d || bytes[1] !== 0x5a) return null;
  const peOffset = bytes.readUInt32LE(0x3c);
  if (peOffset + 6 > bytes.length) return null;
  if (bytes.toString("ascii", peOffset, peOffset + 4) !== "PE\u0000\u0000" && !(bytes[peOffset] === 0x50 && bytes[peOffset + 1] === 0x45 && bytes[peOffset + 2] === 0 && bytes[peOffset + 3] === 0)) return null;
  return bytes.readUInt16LE(peOffset + 4);
}

export function validateAssetEnvelope(name, bytes) {
  if (!Buffer.isBuffer(bytes) || bytes.length === 0) throw new Error(`release asset is empty: ${name}`);
  if (!EXPECTED_ASSETS.includes(name) && !LEGACY_CLI_ASSETS.includes(name)) {
    throw new Error(`unexpected release asset: ${name}`);
  }
  if (name.endsWith(".AppImage")) {
    if (bytes.length < 64 || bytes[0] !== 0x7f || bytes[1] !== 0x45 || bytes[2] !== 0x4c || bytes[3] !== 0x46) {
      throw new Error(`${name} is not an ELF AppImage`);
    }
    if (bytes[4] !== 2 || bytes[5] !== 1 || bytes.readUInt16LE(18) !== 0x3e) {
      throw new Error(`${name} is not an ELF64 x86-64 AppImage`);
    }
    if (bytes.length < 12 || bytes[8] !== 0x41 || bytes[9] !== 0x49 || bytes[10] !== 0x02) {
      throw new Error(`${name} is not a type-2 AppImage`);
    }
    return;
  }
  if (name.endsWith(".dmg")) {
    if (bytes.length < 1024 || bytes.toString("ascii", bytes.length - 512, bytes.length - 508) !== "koly") {
      throw new Error(`${name} is not a UDIF disk image`);
    }
    return;
  }
  if (name.endsWith(".exe")) {
    const machine = peMachine(bytes);
    if (name === "mawam-desktop-windows-amd64-setup.exe") {
      if (machine !== 0x8664 && machine !== 0x014c) {
        throw new Error(`${name} is not an AMD64 or PE32 x86 Windows PE installer executable`);
      }
      return;
    }
    if (machine !== 0x8664) throw new Error(`${name} is not an AMD64 PE executable`);
    return;
  }
  if (name === "mawam-cli-linux-amd64" || name === "mawam_linux_amd64") {
    if (bytes.length < 64 || bytes[0] !== 0x7f || bytes[1] !== 0x45 || bytes[2] !== 0x4c || bytes[3] !== 0x46 || bytes[4] !== 2 || bytes[5] !== 1 || bytes.readUInt16LE(18) !== 0x3e) {
      throw new Error(`${name} is not an ELF64 x86-64 executable`);
    }
    return;
  }
  if (name === "mawam-cli-macos-amd64" || name === "mawam_darwin_amd64") {
    if (bytes.length < 32) throw new Error(`${name} is not a Mach-O executable`);
    const magicLE = bytes.readUInt32LE(0);
    const magicBE = bytes.readUInt32BE(0);
    if (magicLE === 0xfeedfacf) {
      if (bytes.readUInt32LE(4) !== 0x01000007) throw new Error(`${name} is not an x86_64 Mach-O executable`);
      return;
    }
    if (magicBE === 0xfeedfacf) {
      if (bytes.readUInt32BE(4) !== 0x01000007) throw new Error(`${name} is not an x86_64 Mach-O executable`);
      return;
    }
    throw new Error(`${name} is not a 64-bit Mach-O executable`);
  }
}

export function collectLocalAssets(assetsDir) {
  const entries = readdirSync(assetsDir, { withFileTypes: true }).filter((entry) => entry.isFile());
  const names = entries.map((entry) => entry.name);
  validateReleaseAssetNames(names);
  return [...names]
    .sort()
    .map((name) => {
      const fullPath = path.join(assetsDir, name);
      const bytes = readFileSync(fullPath);
      validateAssetEnvelope(name, bytes);
      return { name, path: fullPath, size: statSync(fullPath).size, sha256: sha256Buffer(bytes) };
    });
}

export function buildChecksumsAsset(assets) {
  const text = formatChecksums(assets.map(({ name, sha256 }) => ({ name, sha256 })));
  return { name: CHECKSUMS_ASSET, buffer: Buffer.from(text, "utf8"), sha256: sha256Buffer(Buffer.from(text, "utf8")) };
}

async function downloadAssetBytes(api, asset) {
  if (typeof api.downloadAsset === "function") return api.downloadAsset(asset);
  return Buffer.from(await (await api.requestRaw(asset.url)).arrayBuffer());
}

export async function verifyPublishedRelease({
  api,
  release,
  expectedVersion,
  revision,
  latestPolicy = "require-latest",
}) {
  if (release.draft) throw new Error(`release ${release.tag_name} is still a draft`);
  if (release.prerelease) throw new Error(`release ${release.tag_name} must not be a prerelease`);
  const expectedTag = `v${expectedVersion}`;
  if (release.tag_name !== expectedTag) {
    throw new Error(`published release tag ${release.tag_name} != ${expectedTag}`);
  }
  const assets = release.assets ?? [];
  const actualNames = assets.map((asset) => asset.name).sort();
  const legacyNames = [...LEGACY_CLI_ASSETS, CHECKSUMS_ASSET].sort();
  const body = typeof release.body === "string" ? release.body : "";
  // Preserve the immutable historical three-CLI-asset v0.1.0 release by matching
  // its actual CLI-only notes, not merely the version string. Any release created
  // with the current notes template - including a first v0.1.0 - requires all six assets.
  const legacyInventory = JSON.stringify(actualNames) === JSON.stringify(legacyNames) &&
    body.includes(LEGACY_CLI_RELEASE_PHRASE) &&
    !body.includes(NEW_DESKTOP_RELEASE_PHRASE);
  if (!legacyInventory && release.immutable !== true) {
    throw new Error(`published release ${release.tag_name} is not immutable; enable GitHub immutable releases before publishing new releases`);
  }
  const expectedAssetList = legacyInventory ? LEGACY_CLI_ASSETS : EXPECTED_ASSETS;
  const expectedNames = [...expectedAssetList, CHECKSUMS_ASSET].sort();
  if (JSON.stringify(actualNames) !== JSON.stringify(expectedNames)) {
    throw new Error(`published release assets mismatch: expected ${expectedNames.join(", ")}, found ${actualNames.join(", ") || "(none)"}`);
  }
  const checksumsAsset = assets.find((asset) => asset.name === CHECKSUMS_ASSET);
  const manifest = parseChecksumManifest((await downloadAssetBytes(api, checksumsAsset)).toString("utf8"));
  const expectedAssetNames = [...expectedAssetList].sort();
  if (JSON.stringify([...manifest.keys()].sort()) !== JSON.stringify(expectedAssetNames)) {
    throw new Error(`checksums.txt entries mismatch: expected ${expectedAssetNames.join(", ")}, found ${[...manifest.keys()].sort().join(", ") || "(none)"}`);
  }
  for (const asset of assets) {
    if (asset.name === CHECKSUMS_ASSET) continue;
    const bytes = await downloadAssetBytes(api, asset);
    const digest = sha256Buffer(bytes);
    const expectedDigest = manifest.get(asset.name);
    if (!expectedDigest) throw new Error(`missing checksum entry for published asset ${asset.name}`);
    if (digest !== expectedDigest) {
      throw new Error(`published asset ${asset.name} checksum mismatch: ${digest} != ${expectedDigest}`);
    }
    try {
      validateAssetEnvelope(asset.name, bytes);
    } catch (error) {
      throw new Error(`published asset ${asset.name} envelope invalid: ${error instanceof Error ? error.message : String(error)}`);
    }
  }
  await assertTagCommit(api, expectedTag, revision);
  if (latestPolicy === "require-latest") {
    const latest = await api.getLatestRelease();
    if (!latest || latest.tag_name !== expectedTag) {
      throw new Error(`latest release is ${latest?.tag_name ?? "(none)"}, expected ${expectedTag}`);
    }
  } else if (latestPolicy === "allow-older") {
    const latest = await api.getLatestRelease();
    const expectedParsed = parseStableTag(expectedTag);
    const latestParsed = parseStableTag(latest?.tag_name);
    if (!latest || !latestParsed || !expectedParsed) {
      throw new Error(`latest release is ${latest?.tag_name ?? "(none)"}, expected ${expectedTag} or newer`);
    }
    if (compareVersions(latestParsed, expectedParsed) < 0) {
      throw new Error(`latest release is ${latest.tag_name}, older than ${expectedTag}`);
    }
  } else {
    throw new Error(`unknown latestPolicy: ${latestPolicy}`);
  }
}

async function assertTagCommit(api, tag, revision) {
  if (typeof api.getTagCommit !== "function") return;
  const commitSha = await api.getTagCommit(tag);
  if (commitSha !== revision) {
    throw new Error(`tag ${tag} points at ${commitSha ?? "(missing)"}, expected tested source SHA ${revision}`);
  }
}

function errorMessage(error) {
  return error instanceof Error ? error.message : String(error);
}

export async function publishRelease({
  version,
  revision,
  assetsDir,
  checksumsFile = "",
  runId,
  ref,
  repository,
  api,
  verifyMainHead,
  immutablePolicyToken = "",
  log = (line) => process.stdout.write(`${line}\n`),
}) {
  if (ref !== MAIN_REF) throw new Error(`refusing to publish from ${ref}; releases require ${MAIN_REF}`);
  if (!version || !revision) throw new Error("version and revision are required");
  if (!runId) throw new Error("runId is required to distinguish reruns from fresh dispatches");

  // GitHub's immutable-releases settings endpoint requires repository Administration
  // read access. The workflow-scoped GITHUB_TOKEN cannot request that permission and
  // enabling the repository setting alone does not prove what publication will enforce.
  // Require a read-only policy preflight using a narrowly scoped Administration:read
  // token supplied only to this job; any missing token, permission error, 404, or
  // disabled response fails closed before a draft is created.
  if (!immutablePolicyToken) {
    throw new Error("GitHub immutable releases preflight blocked: configure a repository-scoped read-only Administration:read MAWAM_IMMUTABLE_RELEASES_TOKEN after enabling immutable releases");
  }
  if (typeof api.getImmutableReleasesPolicy !== "function") {
    throw new Error("GitHub immutable releases policy check is unavailable; refusing to publish");
  }
  let immutablePolicy;
  try {
    immutablePolicy = await api.getImmutableReleasesPolicy(immutablePolicyToken);
  } catch (error) {
    const status = error?.status ?? error?.statusCode;
    const suffix = status === 403
      ? " (403: token lacks repository Administration: read permission)"
      : status === 404
        ? " (404: immutable releases disabled or repository not accessible to this token)"
        : status === 401
          ? " (401: immutable policy token rejected)"
          : "";
    throw new Error(`GitHub immutable releases preflight failed${suffix}: ${errorMessage(error)}`);
  }
  if (!immutablePolicy || immutablePolicy.enabled !== true) {
    throw new Error("GitHub immutable releases are disabled for this repository; the owner must enable immutable releases before publication");
  }

  const localAssets = collectLocalAssets(assetsDir);
  const checksumsAsset = buildChecksumsAsset(localAssets);
  if (checksumsFile) {
    const supplied = readFileSync(checksumsFile, "utf8");
    if (supplied !== checksumsAsset.buffer.toString("utf8")) {
      throw new Error("prepared checksums subject does not exactly match local release assets; refusing to publish");
    }
  }
  const localBySha = new Map([
    ...localAssets.map((asset) => [asset.name, asset.sha256]),
    [CHECKSUMS_ASSET, checksumsAsset.sha256],
  ]);
  const checksumsEntries = [...localAssets.map(({ name, sha256 }) => ({ name, sha256 })), { name: CHECKSUMS_ASSET, sha256: checksumsAsset.sha256 }];

  const tags = await api.listTags();
  const releases = await api.listReleases();
  const plan = planPublication({ tags, releases, targetVersion: version, runId, revision });
  if (plan.action === "conflict") {
    const detail = plan.reason === "target-already-published"
      ? `v${version} was already published by another workflow run`
      : plan.reason === "stale-target-version"
        ? `v${version} is not the next patch after ${plan.expected?.tag}; a fresh dispatch must resolve the version again`
        : plan.reason === "run-marker-version-mismatch"
          ? `run ${runId} already has release ${plan.existing?.tag_name} for ${revision}; refusing to create another version`
          : `v${version} cannot be published (${plan.reason})`;
    throw new Error(detail);
  }

  if (plan.action === "already-published") {
    const release = await api.getRelease(plan.release.id);
    await verifyPublishedRelease({ api, release, expectedVersion: version, revision, latestPolicy: "allow-older" });
    const result = { action: "already-published", tag: plan.target.tag, releaseId: release.id, htmlUrl: release.html_url };
    log(`Already published ${plan.target.tag} by run ${runId}; verified immutable release, assets, and tag SHA without moving latest backward.`);
    return result;
  }

  const assertFreshMain = async (phase) => {
    const currentMain = await verifyMainHead();
    if (currentMain !== revision) {
      throw new Error(`stale main publication (${phase}): tested source ${revision} but origin/main is ${currentMain}`);
    }
  };
  await assertFreshMain("before staging");

  for (const draftId of plan.draftsToDelete) {
    await api.deleteRelease(draftId);
  }

  const notes = renderReleaseNotes({
    tag: plan.target.tag,
    version,
    revision,
    assets: localAssets,
    runId,
    repository,
  });
  let release = await api.createDraftRelease({
    tag_name: plan.target.tag,
    target_commitish: revision,
    name: plan.target.tag,
    body: notes,
    draft: true,
    prerelease: false,
  });
  log(`Created draft release ${plan.target.tag} (id ${release.id}) at ${revision}`);

  try {
    for (const asset of localAssets) {
      const buffer = readFileSync(asset.path);
      await api.uploadAsset(release, asset.name, buffer);
    }
    await api.uploadAsset(release, CHECKSUMS_ASSET, checksumsAsset.buffer);
    log("Uploaded six AMD64 CLI/desktop assets and checksums.txt to draft release");

    release = await api.getRelease(release.id);
    const uploadedAssets = release.assets ?? [];
    const uploadedEntries = uploadedAssets.map((asset) => ({ name: asset.name, sha256: localBySha.get(asset.name) }));
    const digestCheck = verifyAssetDigests(checksumsEntries, uploadedEntries);
    if (!digestCheck.ok) throw new Error(`uploaded asset inventory invalid: ${digestCheck.errors.join("; ")}`);
    for (const asset of uploadedAssets) {
      const bytes = await downloadAssetBytes(api, asset);
      const digest = sha256Buffer(bytes);
      if (digest !== localBySha.get(asset.name)) {
        throw new Error(`uploaded asset ${asset.name} checksum mismatch: ${digest} != ${localBySha.get(asset.name)}`);
      }
    }
    await assertFreshMain("immediately before publication");
    if (typeof api.listTags === "function") {
      const tagsNow = await api.listTags();
      if (tagsNow.includes(plan.target.tag)) {
        let sameRevision = false;
        if (typeof api.getTagCommit === "function") {
          sameRevision = (await api.getTagCommit(plan.target.tag)) === revision;
        }
        if (!sameRevision) {
          throw new Error(`release tag ${plan.target.tag} was created concurrently at another commit before publication; aborting`);
        }
      }
    }
  } catch (error) {
    log(`Release ${plan.target.tag} remains an unpublished draft after pre-publication failure; rerun safely reuses/recreates the draft.`);
    throw error;
  }

  try {
    release = await api.publishRelease(release.id, {
      tag_name: plan.target.tag,
      target_commitish: revision,
      name: plan.target.tag,
      draft: false,
      prerelease: false,
      make_latest: "true",
    });
  } catch (patchError) {
    let current;
    try {
      current = await api.getRelease(release.id);
    } catch (reconcileError) {
      log(`Publication request for ${plan.target.tag} failed and its public state is uncertain; rerun will reconcile without incrementing or overwriting a published tag.`);
      throw new Error(
        `release publication for ${plan.target.tag} failed with uncertain public state: ${errorMessage(patchError)}; reconciliation failed: ${errorMessage(reconcileError)}`,
        { cause: patchError },
      );
    }
    if (current.draft) {
      log(`Release ${plan.target.tag} remains an unpublished draft after publication request failure; rerun safely reuses/recreates the draft.`);
      throw patchError;
    }
    try {
      await verifyPublishedRelease({ api, release: current, expectedVersion: version, revision, latestPolicy: "require-latest" });
    } catch (verifyError) {
      log(`Release ${plan.target.tag} is PUBLIC but post-publication reconciliation verification failed; rerun will verify the existing public release without incrementing or overwriting its tag.`);
      throw new Error(
        `release ${plan.target.tag} is public but post-publication verification failed: ${errorMessage(verifyError)}`,
        { cause: verifyError },
      );
    }
    log(`Publication request for ${plan.target.tag} returned an error, but reconciliation confirmed the public release is valid; rerun remains safe.`);
    return { action: "published", reconciled: true, tag: plan.target.tag, releaseId: current.id, htmlUrl: current.html_url };
  }

  try {
    await verifyPublishedRelease({ api, release, expectedVersion: version, revision, latestPolicy: "require-latest" });
  } catch (verifyError) {
    let current = null;
    try {
      current = await api.getRelease(release.id);
    } catch {
      current = null;
    }
    if (current?.draft) {
      log(`Release ${plan.target.tag} remains an unpublished draft after post-publication verification failure; rerun safely reuses/recreates the draft.`);
      throw verifyError;
    }
    log(`Release ${plan.target.tag} is PUBLIC but post-publication verification failed; rerun will verify the existing public release without incrementing or overwriting its tag.`);
    throw new Error(
      `release ${plan.target.tag} is public but post-publication verification failed: ${errorMessage(verifyError)}`,
      { cause: verifyError },
    );
  }

  const result = { action: "published", tag: plan.target.tag, releaseId: release.id, htmlUrl: release.html_url };
  log(`Published ${plan.target.tag} as latest with verified assets, checksums, and tag ${revision}.`);
  return result;
}

export function createGithubApi({ token, repository, fetchFn = globalThis.fetch, apiBase = "https://api.github.com" }) {
  if (!token) throw new Error("GITHUB_TOKEN is required for release publication");
  if (!repository) throw new Error("GITHUB_REPOSITORY is required for release publication");

  async function request(method, urlOrPath, { body, headers = {}, allow404 = false, raw = false, tokenOverride = "" } = {}) {
    const url = urlOrPath.startsWith("http") ? urlOrPath : `${apiBase}${urlOrPath}`;
    const requestHeaders = {
      Accept: raw ? "application/octet-stream" : "application/vnd.github+json",
      Authorization: `Bearer ${tokenOverride || token}`,
      "X-GitHub-Api-Version": "2022-11-28",
      "User-Agent": "masih-awam-workspace-release",
      ...headers,
    };
    let requestBody = body;
    if (body !== undefined && !Buffer.isBuffer(body) && typeof body !== "string") {
      requestHeaders["Content-Type"] = requestHeaders["Content-Type"] ?? "application/json";
      requestBody = JSON.stringify(body);
    }
    const res = await fetchFn(url, { method, headers: requestHeaders, body: requestBody, redirect: "follow" });
    if (allow404 && res.status === 404) return null;
    if (!res.ok) {
      const text = await res.text().catch(() => "");
      const err = new Error(`GitHub API ${method} ${url} failed with HTTP ${res.status}: ${text.slice(0, 500)}`);
      err.status = res.status;
      err.statusCode = res.status;
      throw err;
    }
    if (raw) return res;
    if (res.status === 204) return null;
    const text = await res.text();
    return text ? JSON.parse(text) : null;
  }

  async function listPaginated(pathname) {
    const results = [];
    for (let page = 1; page <= 100; page += 1) {
      const separator = pathname.includes("?") ? "&" : "?";
      const pageItems = await request("GET", `${pathname}${separator}per_page=100&page=${page}`);
      if (!Array.isArray(pageItems)) throw new Error(`expected array from ${pathname}`);
      results.push(...pageItems);
      if (pageItems.length < 100) break;
    }
    return results;
  }

  return {
    request,
    requestRaw: (url) => request("GET", url, { raw: true }),
    async listTags() {
      const refs = await listPaginated(`/repos/${repository}/tags`);
      return refs.map((ref) => ref.name);
    },
    async listReleases() {
      return listPaginated(`/repos/${repository}/releases`);
    },
    async getRelease(id) {
      return request("GET", `/repos/${repository}/releases/${id}`);
    },
    async deleteRelease(id) {
      await request("DELETE", `/repos/${repository}/releases/${id}`, { allow404: true });
    },
    async createDraftRelease(payload) {
      return request("POST", `/repos/${repository}/releases`, { body: payload });
    },
    async uploadAsset(release, name, buffer) {
      const uploadBase = String(release.upload_url).replace(/\{[^}]*\}$/, "");
      const url = `${uploadBase}?name=${encodeURIComponent(name)}`;
      return request("POST", url, {
        body: buffer,
        headers: { "Content-Type": "application/octet-stream", "Content-Length": String(buffer.length) },
      });
    },
    async publishRelease(id, payload) {
      return request("PATCH", `/repos/${repository}/releases/${id}`, { body: payload });
    },
    async getLatestRelease() {
      const latest = await request("GET", `/repos/${repository}/releases/latest`, { allow404: true });
      return latest;
    },
    async downloadAsset(asset) {
      const res = await request("GET", asset.url, { raw: true, headers: { Accept: "application/octet-stream" } });
      return Buffer.from(await res.arrayBuffer());
    },
    async getImmutableReleasesPolicy(policyToken = "") {
      if (!policyToken) {
        throw new Error("immutable releases policy requires a dedicated Administration:read token, not the workflow GITHUB_TOKEN");
      }
      return request("GET", `/repos/${repository}/immutable-releases`, { tokenOverride: policyToken });
    },
    async getTagCommit(tag) {
      const ref = await request("GET", `/repos/${repository}/git/ref/tags/${encodeURIComponent(tag)}`, { allow404: true });
      if (!ref) return null;
      if (ref.object?.type === "commit") return ref.object.sha;
      if (ref.object?.type === "tag") {
        const tagObject = await request("GET", `/repos/${repository}/git/tags/${ref.object.sha}`);
        return tagObject.object?.type === "commit" ? tagObject.object.sha : null;
      }
      return null;
    },
  };
}

export function currentRemoteMainSha(remote = "origin") {
  const res = spawnSync("git", ["ls-remote", remote, "refs/heads/main"], { encoding: "utf8" });
  if (res.status !== 0) throw new Error(`git ls-remote failed: ${res.stderr || res.stdout}`);
  const line = res.stdout.split(/\r?\n/).find(Boolean);
  if (!line) throw new Error(`remote ${remote} has no refs/heads/main`);
  return line.split(/\s+/)[0];
}

async function main() {
  const args = parseArgs(process.argv.slice(2));
  const assetsDir = args["assets-dir"];
  if (!assetsDir) throw new Error("--assets-dir is required");
  const api = createGithubApi({
    token: process.env.GITHUB_TOKEN,
    repository: args.repository ?? process.env.GITHUB_REPOSITORY ?? "",
  });
  const result = await publishRelease({
    version: args.version,
    revision: args.revision,
    assetsDir,
    checksumsFile: args["checksums-file"] ?? "",
    immutablePolicyToken: process.env.MAWAM_IMMUTABLE_RELEASES_TOKEN ?? "",
    runId: args["run-id"] ?? process.env.GITHUB_RUN_ID ?? "",
    ref: args.ref ?? process.env.GITHUB_REF ?? "",
    repository: args.repository ?? process.env.GITHUB_REPOSITORY ?? "",
    api,
    verifyMainHead: async () => args["main-sha"] ?? currentRemoteMainSha(args.remote ?? "origin"),
  });
  process.stdout.write(`${JSON.stringify(result)}\n`);
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  main().catch((error) => {
    console.error(`publish: ${error instanceof Error ? error.message : String(error)}`);
    process.exit(1);
  });
}
