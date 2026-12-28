import { createHash } from "node:crypto";

export const RELEASE_MARKER_PREFIX = "mawam-release";

const STABLE_TAG_RE = /^v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$/;
const SHA256_RE = /^[a-f0-9]{64}$/;

export function parseStableTag(tag) {
  if (typeof tag !== "string") return null;
  const match = STABLE_TAG_RE.exec(tag.trim());
  if (!match) return null;
  const major = Number(match[1]);
  const minor = Number(match[2]);
  const patch = Number(match[3]);
  return { tag: `v${major}.${minor}.${patch}`, version: `${major}.${minor}.${patch}`, major, minor, patch };
}

export function compareVersions(a, b) {
  for (const key of ["major", "minor", "patch"]) {
    if (a[key] !== b[key]) return a[key] - b[key];
  }
  return 0;
}

export function highestStableTag(tags) {
  let highest = null;
  for (const raw of tags ?? []) {
    const parsed = parseStableTag(raw);
    if (!parsed) continue;
    if (!highest || compareVersions(parsed, highest) > 0) highest = parsed;
  }
  return highest;
}

export function nextPatchVersion(tags) {
  const highest = highestStableTag(tags);
  if (!highest) return parseStableTag("v0.1.0");
  return parseStableTag(`v${highest.major}.${highest.minor}.${highest.patch + 1}`);
}

export function normalizeSha256(value) {
  if (typeof value !== "string") return null;
  const normalized = value.trim().toLowerCase();
  if (!SHA256_RE.test(normalized) || /^0{64}$/.test(normalized)) return null;
  return normalized;
}

export function sha256Buffer(buffer) {
  return createHash("sha256").update(buffer).digest("hex");
}

export function formatChecksums(entries) {
  const rows = [...entries]
    .map((entry) => {
      const digest = normalizeSha256(entry.sha256);
      if (!digest) throw new Error(`invalid sha256 for ${entry.name}`);
      if (!entry.name || entry.name.includes("/") || entry.name.includes("\n")) {
        throw new Error(`invalid asset name ${JSON.stringify(entry.name)}`);
      }
      return { name: entry.name, sha256: digest };
    })
    .sort((a, b) => a.name.localeCompare(b.name));
  return `${rows.map((row) => `${row.sha256}  ${row.name}`).join("\n")}\n`;
}

export function parseChecksumManifest(text) {
  const entries = new Map();
  for (const rawLine of String(text ?? "").split(/\r?\n/)) {
    const line = rawLine.trim();
    if (!line || line.startsWith("#")) continue;
    const match = /^([a-fA-F0-9]{64})\s+\*?([^/\s]+)$/.exec(line);
    if (!match) throw new Error(`malformed checksum line: ${rawLine}`);
    const digest = normalizeSha256(match[1]);
    if (!digest) throw new Error(`placeholder or invalid checksum for ${match[2]}`);
    if (entries.has(match[2])) throw new Error(`duplicate checksum entry for ${match[2]}`);
    entries.set(match[2], digest);
  }
  return entries;
}

export function releaseMarker(runId, revision) {
  return `<!-- ${RELEASE_MARKER_PREFIX} run=${String(runId)} revision=${String(revision)} -->`;
}

export function parseReleaseMarker(body) {
  const match = new RegExp(`<!--\\s*${RELEASE_MARKER_PREFIX}\\s+run=([^\\s]+)\\s+revision=([^\\s]+)\\s*-->`).exec(String(body ?? ""));
  if (!match) return null;
  return { runId: match[1], revision: match[2] };
}

export function renderReleaseNotes({ tag, version, revision, assets, checksums, runId, repository = "Masih-Awam/Masih-Awam-Workspace" }) {
  const assetRows = [...assets]
    .sort((a, b) => a.name.localeCompare(b.name))
    .map((asset) => `| \`${asset.name}\` | \`${asset.sha256}\` |`)
    .join("\n");
  return `## Masih Awam Workspace ${tag}

Masih Awam Workspace release for AMD64 (x64) with standalone headless \`mawam\` CLI binaries and native Wails v3 desktop packages sharing one embedded Studio runtime. First release is \`v0.1.0\`; each subsequent successful fresh \`main\` dispatch increments the patch version.

- Version: \`${version}\`
- Exact tested source SHA: \`${revision}\`
- Download latest: https://github.com/${repository}/releases/latest/download/
- Download exact version: https://github.com/${repository}/releases/download/${tag}/

### Assets

| Asset | SHA-256 |
| --- | --- |
${assetRows}

The same digests are published in \`checksums.txt\`. Verify before running:

\`\`\`bash
sha256sum -c checksums.txt              # Linux: macOS use shasum -a 256 -c checksums.txt
chmod +x mawam_linux_amd64
# Desktop: ./mawam_linux_amd64.AppImage   (CLI: ./mawam_linux_amd64.AppImage cli version)
# macOS: open mawam_darwin_amd64.dmg; CLI inside Masih Awam Workspace.app/Contents/MacOS/mawam
# Windows: mawam_windows_amd64_setup.exe (per-user install) or raw mawam_windows_amd64.exe; verify with Get-FileHash -Algorithm SHA256
\`\`\`

### Platform notes

- Desktop packages include the matching bundled CLI runtime and share projects, credentials, database, daemon and MCP state with the standalone CLI.
- Linux AppImage requires GTK3 and WebKitGTK 4.1 (bundled runtime except distro crypto/loader ABI providers); use FUSE or the documented extract-and-run fallback. Windows setup requires Microsoft Edge WebView2 Evergreen Runtime; macOS requires macOS 12+ on Intel x64.
- The Windows CLI runs natively, but native sandbox Node.js provisioning and OS-level sandboxing require Linux or macOS (WSL2 recommended).
- Intel macOS (\`darwin/amd64\`) is verified on an Intel x64 runner; Apple Silicon requires Go source build and is not part of this release.
- Windows/macOS packages are unsigned: expect SmartScreen/Gatekeeper warnings; signing/notarization is out of scope.
- No ARM64 assets or npm registry publication are included in this release.

${releaseMarker(runId, revision)}`;
}

export function planPublication({ tags = [], releases = [], targetVersion, runId, revision }) {
  const target = parseStableTag(`v${String(targetVersion ?? "").replace(/^v/, "")}`);
  if (!target) return { action: "conflict", reason: "invalid-target-version" };

  const parsedReleases = releases.filter((release) => release && typeof release.tag_name === "string");
  const mismatchedRunRelease = parsedReleases.find((release) => {
    const marker = parseReleaseMarker(release.body);
    if (!marker || String(marker.runId) !== String(runId) || marker.revision !== revision) return false;
    return parseStableTag(release.tag_name)?.tag !== target.tag;
  });
  if (mismatchedRunRelease) {
    return {
      action: "conflict",
      reason: "run-marker-version-mismatch",
      target,
      existing: mismatchedRunRelease,
    };
  }
  const publishedTarget = parsedReleases.find((release) => !release.draft && release.tag_name === target.tag);
  if (publishedTarget) {
    const marker = parseReleaseMarker(publishedTarget.body);
    if (marker && String(marker.runId) === String(runId) && marker.revision === revision) {
      return { action: "already-published", target, release: publishedTarget };
    }
    return { action: "conflict", reason: "target-already-published", target, release: publishedTarget };
  }

  const normalizedTags = [...tags];
  const targetTagExists = normalizedTags.some((tag) => parseStableTag(tag)?.tag === target.tag);
  if (targetTagExists) return { action: "conflict", reason: "tag-already-exists", target };

  const expected = nextPatchVersion(normalizedTags);
  if (compareVersions(expected, target) !== 0) {
    return { action: "conflict", reason: "stale-target-version", target, expected };
  }

  const draftsToDelete = parsedReleases
    .filter((release) => release.draft && (release.tag_name === target.tag || parseStableTag(release.tag_name)?.tag === target.tag))
    .map((release) => release.id)
    .filter((id) => id !== undefined && id !== null);

  return { action: "publish", target, expected, draftsToDelete };
}

export function verifyAssetDigests(expectedEntries, actualEntries) {
  const expected = Array.isArray(expectedEntries)
    ? new Map(expectedEntries.map((entry) => [entry.name, normalizeSha256(entry.sha256)]))
    : new Map(Object.entries(expectedEntries ?? {}).map(([name, digest]) => [name, normalizeSha256(digest)]));
  const actual = new Map(actualEntries.map((entry) => [entry.name, normalizeSha256(entry.sha256)]));
  const errors = [];
  for (const [name, digest] of expected) {
    if (!digest) errors.push(`invalid expected digest for ${name}`);
    else if (!actual.has(name)) errors.push(`missing asset ${name}`);
    else if (actual.get(name) !== digest) errors.push(`digest mismatch for ${name}`);
  }
  for (const name of actual.keys()) {
    if (!expected.has(name)) errors.push(`unexpected asset ${name}`);
  }
  return { ok: errors.length === 0, errors };
}
