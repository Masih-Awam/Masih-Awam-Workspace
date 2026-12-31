import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import path from "node:path";
import test from "node:test";

const repoRoot = path.resolve(import.meta.dirname, "..", "..");
const workflowDir = path.join(repoRoot, ".github", "workflows");

test("exactly one workflow entry point exists and only workflow_dispatch triggers it", () => {
  const workflowFiles = readdirSync(workflowDir).filter((name) => /\.ya?ml$/.test(name));
  assert.deepEqual(workflowFiles, ["ci.yml"]);
  const text = readFileSync(path.join(workflowDir, "ci.yml"), "utf8");
  assert.match(text, /^name: CI & Release$/m);
  assert.match(text, /^on:\n  workflow_dispatch:\n\nconcurrency:/m);
  const onSection = /^on:\n([\s\S]*?)^[A-Za-z]/m.exec(text)?.[1] ?? "";
  assert.equal(onSection.trim(), "workflow_dispatch:");
  assert.equal(/\b(push|pull_request|schedule|release|repository_dispatch|tags)\s*:/.test(onSection), false);
  assert.equal(/arm64/i.test(text), false);
  assert.equal(/db-integration\.yml/.test(text), false);
});

test("workflow preserves validation jobs, explicit release gating, and least-privilege permissions", () => {
  const text = readFileSync(path.join(workflowDir, "ci.yml"), "utf8");
  assert.match(text, /^permissions:\n  contents: read$/m);
  assert.match(text, /^  test-frontend:\n    name: Frontend Fast Check$/m);
  assert.match(text, /^  test-backend:\n    name: Backend Fast Check$/m);
  for (const job of [
    "resolve-version",
    "test-frontend",
    "test-backend",
    "release-gates",
    "connector-sqlite",
    "connector-postgres",
    "connector-mysql",
    "connector-mariadb",
    "e2e-connectivity",
    "build-release",
    "publish-release",
  ]) {
    assert.match(text, new RegExp(`^  ${job}:$`, "m"), `missing job ${job}`);
  }
  assert.equal(/\breport-status\b/.test(text), false, "manual workflow must not report required commit statuses");
  assert.equal((text.match(/^      statuses: write$/gm) ?? []).length, 0, "workflow must not request statuses: write");
  const publishIndex = text.indexOf("\n  publish-release:\n");
  const publishJob = text.slice(publishIndex);
  assert.match(publishJob, /^    if: github\.ref == 'refs\/heads\/main'$/m);
  assert.match(publishJob, /^    permissions:\n      contents: write\n      id-token: write\n      attestations: write$/m);
  assert.match(publishJob, /^      group: mawam-release-publish$/m);
  assert.match(publishJob, /^      cancel-in-progress: false$/m);
  assert.match(publishJob, /scripts\/release\/publish\.mjs/);
  for (const requiredNeed of [
    "resolve-version",
    "build-release",
    "test-frontend",
    "test-backend",
    "release-gates",
    "connector-sqlite",
    "connector-postgres",
    "connector-mysql",
    "connector-mariadb",
    "e2e-connectivity",
  ]) {
    assert.match(publishJob, new RegExp(`^      - ${requiredNeed}$`, "m"));
  }
  assert.match(text, /node --test cli\/test\/\*\.test\.mjs/);
  assert.equal(/contents: write/.test(text.slice(0, publishIndex)), false, "only publish job may request write permission");
});

test("workflow resolves reruns by run marker and uses attempt-safe exact artifacts", () => {
  const text = readFileSync(path.join(workflowDir, "ci.yml"), "utf8");
  assert.match(text, /gh api --paginate --slurp "repos\/\$GITHUB_REPOSITORY\/releases\?per_page=100"/);
  assert.match(text, /--run-id "\$GITHUB_RUN_ID"/);
  assert.match(text, /--releases-file "\$RUNNER_TEMP\/release-list\.json"/);

  const uploadBlocks = text.split("uses: actions/upload-artifact@cf430e030ddbb5b0abf93d22962f4752f3646cd9 # v7").slice(1);
  assert.equal(uploadBlocks.length, 4, "expected SPA, Windows screenshot evidence, native release assets, and retained SBOM uploads");
  for (const block of uploadBlocks) {
    assert.match(block.slice(0, 400), /overwrite: true/, "every artifact upload must overwrite on retry");
  }
  assert.match(uploadBlocks[0].slice(0, 400), /name: frontend-app-dist/);
  assert.match(text, /name: windows-desktop-smoke-screenshot\n          path: windows-desktop-smoke\.png\n          if-no-files-found: error\n          overwrite: true/);
  assert.equal((text.match(/^          overwrite: true$/gm) ?? []).length, 4);
  for (const name of ["release-linux", "release-windows", "release-darwin"]) {
    assert.match(text, new RegExp(`^          name: ${name}$`, "m"));
  }
  for (const step of [
    "node scripts/desktop/package.mjs",
    "node scripts/release/desktop-smoke.mjs",
    "node scripts/desktop/native-smoke.mjs",
    "github.com/wailsapp/wails/v3/cmd/wails3@v3.2.0",
    "libwebkit2gtk-4.1-dev",
    "choco install nsis",
  ]) {
    assert.ok(text.includes(step), `workflow missing desktop packaging/smoke step: ${step}`);
  }
  assert.equal((text.match(/^          digest-mismatch: error$/gm) ?? []).length, 3);
  assert.equal(/pattern: release-\*/.test(text), false);
  assert.equal(/merge-multiple: true/.test(text), false);
  for (const step of [
    "go vet -tags \"production,gtk3\" ./...",
    "go test -race -tags \"production,gtk3\" ./...",
    "golang.org/x/vuln/cmd/govulncheck@v1.11.0 -tags=production,gtk3 ./...",
    "working-directory: backend/cmd/mawam-desktop",
    "--platform windows --artifact \"dist-release/mawam-desktop-windows-amd64-setup.exe\"",
    "--platform darwin --artifact \"dist-release/mawam-desktop-macos-amd64.dmg\"",
  ]) {
    assert.ok(text.includes(step), `workflow missing nested/desktop native verification step: ${step}`);
  }
  assert.equal(text.includes("--capability-only"), false, "release build must not use capability-only desktop smoke");
  assert.equal(text.includes("--allow-headless-skip"), false, "release build must not skip headless GUI launch");
});

test("build matrix contains exactly Linux, Windows, and macOS AMD64 targets", () => {
  const text = readFileSync(path.join(workflowDir, "ci.yml"), "utf8");
  for (const asset of ["mawam-cli-linux-amd64", "mawam-cli-windows-amd64.exe", "mawam-cli-macos-amd64"]) {
    assert.ok(text.includes(`asset: ${asset}`), `missing asset ${asset}`);
  }
  const assetLines = [...text.matchAll(/^\s+asset:\s+(\S+)$/gm)].map((match) => match[1]);
  assert.deepEqual(assetLines.sort(), ["mawam-cli-linux-amd64", "mawam-cli-macos-amd64", "mawam-cli-windows-amd64.exe"]);
  const desktopAssetLines = [...text.matchAll(/^\s+desktop_asset:\s+(\S+)$/gm)].map((match) => match[1]);
  assert.deepEqual(desktopAssetLines.sort(), [
    "mawam-desktop-linux-amd64.AppImage",
    "mawam-desktop-macos-amd64.dmg",
    "mawam-desktop-windows-amd64-setup.exe",
  ]);
  assert.match(text, /^\s+os: macos-15-intel$/m);
  assert.match(text, /^\s+os: windows-latest$/m);
  assert.match(text, /^\s+os: ubuntu-latest$/m);
  assert.match(text, /GOARCH: amd64/);
  assert.match(text, /node scripts\/release\/smoke\.mjs/);
  for (const required of [
    "Native runtime egress gate",
    "if: matrix.platform == 'windows' || matrix.platform == 'darwin'",
    'MAWAM_NATIVE_SANDBOX_REQUIRED: "1"',
    "TestNative${{ matrix.platform == 'windows' && 'Windows' || 'Darwin' }}RuntimeEgressGate",
  ]) {
    assert.ok(text.includes(required), `workflow missing native runtime egress gate contract: ${required}`);
  }
  const nativeGateIndex = text.indexOf("Native runtime egress gate");
  assert.ok(nativeGateIndex > text.indexOf("Provision native Windows sandbox"));
  assert.ok(nativeGateIndex < text.indexOf("Upload native release assets"));
});

test("workflow pins all actions to verified commit SHAs, runtimes, checksum modes, and release provenance", () => {
  const text = readFileSync(path.join(workflowDir, "ci.yml"), "utf8");
  for (const match of text.matchAll(/^\s*(?:-\s+)?uses:\s*(\S+)\s*(?:#\s*(.*))?$/gm)) {
    const [, ref, comment] = match;
    assert.match(ref, /@[0-9a-f]{40}$/, `action ${ref} must be pinned to a full commit SHA`);
    assert.match(comment ?? "", /\bv\d+\b/, `pinned action ${ref} must carry a readable version comment`);
  }
  assert.equal(/actions\/[^@\s]+@v\d+/.test(text), false, "tag-pinned actions are forbidden");
  assert.equal(text.includes("govulncheck@latest"), false, "govulncheck must be version-pinned");
  assert.equal(text.includes("npm install --workspaces=false"), false, "CI must use npm ci");
  assert.match(text, /npm ci --workspaces=false/);
  assert.equal(/node-version:\s*26\s*$/m.test(text), false, "Node version must be exact");
  assert.equal((text.match(/node-version: "26\.15\.1"/g) ?? []).length, 7);
  assert.equal((text.match(/go-version: "1\.27\.5"/g) ?? []).length, 8);
  assert.equal((text.match(/toolchain: "1\.101\.0"/g) ?? []).length, 1);
  assert.equal(text.includes("sh.rustup.rs") || text.includes("win.rustup.rs"), false, "floating Rust installers are forbidden");
  for (const digest of [
    "postgres:17-alpine@sha256:84962f84a57fd2e6333de040999ad81cb6497e10bbf428579955fec06c5db325",
    "mysql:8.4@sha256:40cbe63f35f4ebcf8261d4bf3eceabce8a7d0043fef38b36315206a0c91a60ea",
    "mariadb:11@sha256:2b25eed044d8a905fc485627cd479a424b44561ae5f5a39b63cc3e89edbb20d8",
  ]) {
    assert.ok(text.includes(digest), `service image must be digest-pinned: ${digest}`);
  }
  assert.equal((text.match(/persist-credentials: false/g) ?? []).length, 11, "every checkout step must disable persisted credentials");
  assert.match(text, /uses: actions\/attest-build-provenance@[0-9a-f]{40}/);
  assert.match(text, /scripts\/release\/sbom\.mjs/);
  assert.match(text, /subject-path: \|\n\s+release-assets\/mawam-cli-linux-amd64/);
  assert.match(text, /attestation-artifacts\/checksums\.txt/);
  assert.match(text, /attestation-artifacts\/sbom\.cdx\.json/);
});

test("publish workflow generates and verifies SBOM/checksums/attestation before public release and scopes immutable policy token", () => {
  const text = readFileSync(path.join(workflowDir, "ci.yml"), "utf8");
  const publishJob = text.slice(text.indexOf("\n  publish-release:\n"));
  const sbomIdx = publishJob.indexOf("scripts/release/sbom.mjs");
  const checksumsIdx = publishJob.indexOf("scripts/release/checksums.mjs");
  const attestIdx = publishJob.indexOf("uses: actions/attest-build-provenance@");
  const verifyIdx = publishJob.indexOf("Verify prepublication attestations and source/workflow identity");
  const publishIdx = publishJob.indexOf("scripts/release/publish.mjs");
  assert.ok(sbomIdx > 0 && checksumsIdx > sbomIdx, "SBOM and checksum subject must be generated");
  assert.ok(attestIdx > checksumsIdx, "attestation must follow SBOM/checksums");
  assert.ok(verifyIdx > attestIdx, "prepublication attestation verification must follow attestation");
  assert.ok(publishIdx > verifyIdx, "public release publish must run only after attestation verification succeeds");
  const verifyBlock = publishJob.slice(verifyIdx, publishIdx);
  for (const needle of [
    "gh attestation verify",
    "--signer-workflow \"github.com/$GITHUB_REPOSITORY/.github/workflows/ci.yml\"",
    "--source-digest \"$GITHUB_SHA\"",
    "--source-ref \"$GITHUB_REF\"",
    "--predicate-type \"https://slsa.dev/provenance/v1\"",
    "--deny-self-hosted-runners",
    "scripts/release/verify-attestations.mjs",
    "--workflow \".github/workflows/ci.yml\"",
    "attestation-verification",
    "mawam-cli-linux-amd64",
    "release-assets/$name",
    "attestation-artifacts/checksums.txt",
    "attestation-artifacts/sbom.cdx.json",
  ]) {
    assert.ok(verifyBlock.includes(needle), `attestation verification step missing ${needle}`);
  }
  assert.equal(verifyBlock.includes("continue-on-error"), false, "attestation verification must not be continue-on-error");
  assert.equal(/^ +if: /m.test(verifyBlock), false, "attestation verification must always execute before publish");
  assert.match(publishJob, /name: release-sbom/);
  assert.match(publishJob, /MAWAM_IMMUTABLE_RELEASES_TOKEN: \$\{\{ secrets\.MAWAM_IMMUTABLE_RELEASES_TOKEN \}\}/);
  assert.equal(/MAWAM_IMMUTABLE_RELEASES_ENABLED/.test(publishJob), false, "no owner-variable confirmation may bypass the read-only policy API preflight");
  assert.match(publishJob, /--checksums-file "attestation-artifacts\/checksums\.txt"/);
});
