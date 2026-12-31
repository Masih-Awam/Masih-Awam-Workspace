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

const ASSET_METADATA = new Map([
  ["mawam-desktop-windows-amd64-setup.exe", { platform: "Windows x64", type: "Desktop App (GUI + bundled CLI)" }],
  ["mawam-cli-windows-amd64.exe", { platform: "Windows x64", type: "Standalone CLI (headless/terminal)" }],
  ["mawam-desktop-linux-amd64.AppImage", { platform: "Linux x64", type: "Desktop App (GUI + bundled CLI)" }],
  ["mawam-cli-linux-amd64", { platform: "Linux x64", type: "Standalone CLI (headless/terminal)" }],
  ["mawam-desktop-macos-amd64.dmg", { platform: "Intel macOS x64", type: "Desktop App (GUI + bundled CLI)" }],
  ["mawam-cli-macos-amd64", { platform: "Intel macOS x64", type: "Standalone CLI (headless/terminal)" }],
]);

export function renderReleaseNotes({ tag, version, revision, assets, checksums, runId, repository = "Masih-Awam/Masih-Awam-Workspace" }) {
  const assetOrder = [
    "mawam-desktop-windows-amd64-setup.exe",
    "mawam-cli-windows-amd64.exe",
    "mawam-desktop-linux-amd64.AppImage",
    "mawam-cli-linux-amd64",
    "mawam-desktop-macos-amd64.dmg",
    "mawam-cli-macos-amd64",
  ];
  const orderIndex = (name) => {
    const idx = assetOrder.indexOf(name);
    return idx === -1 ? assetOrder.length : idx;
  };
  const assetRows = [...assets]
    .sort((a, b) => orderIndex(a.name) - orderIndex(b.name) || a.name.localeCompare(b.name))
    .map((asset) => {
      const meta = ASSET_METADATA.get(asset.name) ?? { platform: "AMD64", type: "Binary" };
      return `| ${meta.platform} | ${meta.type} | \`${asset.name}\` | \`${asset.sha256}\` |`;
    })
    .join("\n");
  return `## Masih Awam Workspace ${tag}

Masih Awam Workspace release for AMD64 (x64) with standalone headless \`mawam\` CLI binaries and native Wails v3 desktop packages sharing one embedded Studio runtime. First release is \`v0.1.0\`; each subsequent successful fresh \`main\` dispatch increments the patch version.

- **Version:** \`${version}\`
- **Source commit:** \`${revision}\`
- **Latest download base:** https://github.com/${repository}/releases/latest/download/
- **Pinned version base:** https://github.com/${repository}/releases/download/${tag}/

### Which file should I download?

- **Desktop App (\`mawam-desktop-*\`)** — Recommended for most users. Installs or runs the native GUI application and **already includes the matching \`mawam\` CLI** inside the package.
- **Standalone CLI (\`mawam-cli-*\`)** — Portable headless binary for terminals, scripts, CI, or browser-only \`mawam start --open\` / \`mawam serve\` usage.

Both share the same projects, database, credentials, daemon, and MCP state under XDG / \`MAWAM_HOME\`.

### Downloads & SHA-256 Checksums

| Platform | Type | Asset | SHA-256 |
| --- | --- | --- | --- |
${assetRows}

All SHA-256 digests are also published in \`checksums.txt\`.

### Verify & Install

**Linux x64**

\`\`\`bash
sha256sum -c checksums.txt --ignore-missing
# Desktop App (GUI + bundled CLI)
chmod +x mawam-desktop-linux-amd64.AppImage
./mawam-desktop-linux-amd64.AppImage
# Standalone CLI
chmod +x mawam-cli-linux-amd64
./mawam-cli-linux-amd64 doctor && ./mawam-cli-linux-amd64 start --open
\`\`\`

**Intel macOS x64**

\`\`\`bash
shasum -a 256 -c checksums.txt --ignore-missing
# Desktop App: open mawam-desktop-macos-amd64.dmg and drag to Applications
# Bundled CLI: "/Applications/Masih Awam Workspace.app/Contents/MacOS/mawam" version
# Standalone CLI
chmod +x mawam-cli-macos-amd64
./mawam-cli-macos-amd64 doctor && ./mawam-cli-macos-amd64 start --open
\`\`\`

**Windows x64 (PowerShell)**

\`\`\`powershell
Get-FileHash -Algorithm SHA256 mawam-desktop-windows-amd64-setup.exe
Get-FileHash -Algorithm SHA256 mawam-cli-windows-amd64.exe
# Desktop App: run mawam-desktop-windows-amd64-setup.exe (per-user installer; includes mawam.exe)
# Standalone CLI: .\\mawam-cli-windows-amd64.exe doctor
\`\`\`

### Platform Notes & Requirements

- **Linux:** AppImage requires glibc x86-64 with GTK3/WebKitGTK 4.1. If FUSE is unavailable, run with \`APPIMAGE_EXTRACT_AND_RUN=1 ./mawam-desktop-linux-amd64.AppImage\` or \`--appimage-extract\`.
- **Windows:** Desktop installer requires Microsoft Edge WebView2 Evergreen Runtime. Native Windows AMD64 CLI supports OS-isolated managed workloads after a one-time elevated 'mawam sandbox-setup' (Windows 10 1809+); WSL2 and Docker remain optional.
- **macOS:** Verified on Intel x64 (\`darwin/amd64\`, macOS 12+). Apple Silicon (ARM64) is not part of this release.
- **Unsigned binaries:** Windows and macOS packages are currently unsigned; expect SmartScreen or Gatekeeper warnings on first launch (right-click -> Open on macOS).
- **Scope:** No ARM64 assets or npm registry publication are included in this release.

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

  const targetDrafts = parsedReleases.filter(
    (release) => release.draft && (release.tag_name === target.tag || parseStableTag(release.tag_name)?.tag === target.tag),
  );
  const foreignDraft = targetDrafts.find((release) => {
    const marker = parseReleaseMarker(release.body);
    return !marker || String(marker.runId) !== String(runId) || marker.revision !== revision;
  });
  if (foreignDraft) {
    return { action: "conflict", reason: "foreign-draft-exists", target, existing: foreignDraft };
  }
  const draftsToDelete = targetDrafts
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
