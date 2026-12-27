# CI, Native CLI Releases & Patch Versioning

One manually dispatched workflow owns all checks and AMD64 native CLI releases. Pushes, pull requests, merges, tags, schedules, and other workflows never trigger it.

```mermaid
flowchart TD
  M["Owner-authorized workflow_dispatch"] --> Q["All CI checks (resolve, frontend, backend, security, DB, E2E) + build/smoke"]
  Q --> S["Report Required Commit Status: fail-closed aggregate commit statuses on exact tested SHA"]
  Q --> P{"All validation jobs passed?"}
  P -- No --> X["Stop: no tag, draft, or release"]
  P -- Yes --> B{"Dispatch ref is protected main?"}
  B -- No --> V["Validation only (dev build uses 0.0.0-dev; commit statuses still reported)"]
  B -- Yes --> N["Resolve version: reuse run-ID marker release if rerun, else next patch"]
  N --> A["Build and verify linux/windows/darwin AMD64"]
  A --> C["SHA-256 checksums.txt + overwrite-safe artifact upload"]
  C --> M2["Recheck origin/main immediately before public PATCH"]
  M2 --> V2["Publish draft -> verify release/tag/latest or reconcile public failure"]
```

## Workflow Entry Point

- **Only workflow:** [`.github/workflows/ci.yml`](../.github/workflows/ci.yml)
- **Only trigger:** `workflow_dispatch`. There is no `push`, `pull_request`, `schedule`, `tag`, `release`, `repository_dispatch`, or indirect automatic dispatch.
- **Agents:** Never dispatch, rerun, or enable automatic CI unless the owner explicitly requests that specific run. Independent implementation approval does **not** authorize CI. See [AGENTS.md](../AGENTS.md) §0/§3/§6 and [CONTRIBUTING.md](../CONTRIBUTING.md) §7.
- **Canonical branches:** development lands on `dev` in canonical `Masih-Awam/Masih-Awam-Workspace`; only owner-authorized releases merge `dev` → `main`.
- **Runners:** GitHub-hosted runners only — never a Workspace project sandbox or owner infrastructure.

### Owner Dispatch Commands

Run only when the owner explicitly authorizes that CI run:

```bash
# Validation-only PR candidate check on canonical dev: all checks + build/smoke + commit statuses, never publishes
gh workflow run ci.yml --repo Masih-Awam/Masih-Awam-Workspace --ref dev

# Release from canonical protected main: all checks + build/smoke + patch release automatically
gh workflow run ci.yml --repo Masih-Awam/Masih-Awam-Workspace --ref main
```

## Preserved Check Set & Required Status Reporting

Required protected-main check names remain exactly **`Frontend Fast Check`** and **`Backend Fast Check`**.

| Job | Covers |
| --- | --- |
| `Frontend Fast Check` | `apps/` test/lint/build, `web/` lint/build/test, CLI + release helper tests, skill sync diff, 800-line max-lines gate; uploads shared `frontend-app-dist` artifact with `overwrite: true` |
| `Backend Fast Check` | Go fmt, vet, golangci-lint, race tests, unified binary build with injected version/revision, version + doctor smoke |
| `Release Security Gates` | `npm audit` for `apps/` and `web/`, `govulncheck ./...` |
| `Connector SQLite` / `Connector PostgreSQL 17` / `Connector MySQL 8.4` / `Connector MariaDB 11` | Live connector race tests |
| `E2E App -> Sandbox -> DB Smoke` | Live app → sandbox → four-database connectivity smoke |
| `Build & Verify AMD64 CLI (linux/windows/darwin)` | Builds each native AMD64 executable with embedded Studio UI/skills, verifies version/help/doctor/embedded UI/server smoke, uploads asset with `overwrite: true` |
| `Report Required Commit Status` | `if: always()`; posts fail-closed commit statuses for `Frontend Fast Check` and `Backend Fast Check` on the exact tested `github.sha` |
| `Publish AMD64 CLI Release` | Main-only; globally serialized publication after every check and all three assets pass |

Validation-only `dev` dispatches run the same checks and build/smoke jobs with version `0.0.0-dev`, but the publish job is skipped. Only a `main` dispatch can publish.

### Manual-Only Required Status Compatibility

GitHub does not evaluate job checks created by a `workflow_dispatch` workflow as pull-request required status checks, and manually creating check runs with `GITHUB_TOKEN` can remain "Expected" because check runs belong to check suites. The workflow therefore reports explicit **commit statuses** instead:

- Job `Report Required Commit Status` depends on every validation/build job (`resolve-version`, frontend, backend, security gates, all four connectors, E2E, build-release) and runs with `if: always()`.
- It computes a fail-closed aggregate: `success` only when **all** ten dependency results are exactly `success`; any failure, cancellation, skip, missing result, or malformed input posts `failure` and the job exits non-zero.
- It calls `POST /repos/{owner}/{repo}/statuses/{sha}` for exact `github.sha` with the two required contexts `Frontend Fast Check` and `Backend Fast Check`, plus workflow-run `target_url` and a bounded description (≤ 140 chars). It does not create check runs and does not trigger workflows.
- Token permissions stay least-privilege: top-level `contents: read`; only this job adds `statuses: write` (with `contents: read`); only `Publish AMD64 CLI Release` has `contents: write`.
- If the reporting job is cancelled or crashes before posting, no success status exists, so the required checks stay fail-closed.

### Attempt-Safe Artifact Retry Behavior

- All `actions/upload-artifact@v7` steps use static run-scoped names (`frontend-app-dist`, `release-linux`, `release-windows`, `release-darwin`) with `overwrite: true`. On a whole or partial rerun of the same workflow run, uploading replaces any existing same-name artifact (old artifact is deleted and a new artifact ID is created) rather than colliding or appending.
- `publish-release` downloads the exact three release artifact names with `digest-mismatch: error`; no `release-*` wildcard or `merge-multiple` selection is used.
- Whole-workflow reruns rebuild/replace producers before dependents start. Partial "rerun failed jobs" retries that keep a successful producer reuse its artifact from the same run/SHA; if a producer reruns, downstream dependents wait for the replaced artifact. A missing or digest-mismatched artifact fails closed and never publishes.

## Versioning & Tag Rules

- Tags are `v0.1.0`, `v0.1.1`, `v0.1.2`, ... (`vMAJOR.MINOR.PATCH`).
- For a fresh `main` dispatch (no matching run marker), the next version is the highest existing valid stable tag with patch + 1; if no valid stable tag exists, the first release is `v0.1.0`.
- Before choosing a new patch, `resolve-version` lists releases and looks for the release body marker `<!-- mawam-release run=<run_id> revision=<sha> -->` matching the current workflow run ID and exact tested source SHA. If found, it pins that release's original version/tag (draft or published) so a whole-workflow rerun never resolves or publishes the next patch.
- Published releases are immutable: a same-run rerun verifies the existing release/assets/tag SHA without creating a draft or PATCHing again. An older-release rerun is allowed when `latest` still points to that release or a newer stable release; it never moves `latest` backward and never requires the older release to still be latest.
- A run marker for the same run ID + revision under a different tag is a hard conflict (`run-marker-version-mismatch`); a second release for the same run is refused.
- Commit count and dates are never used for versions. Malformed tags and prereleases are ignored.
- No version-bump commits are pushed to `main`; version and exact tested source SHA are injected with `-ldflags` into `backend/internal/buildinfo` and reported by `mawam version`, `mawam help`, `mawam doctor --json`, `/healthz` headers (`X-Source-Version`, `X-Source-Revision`), logs, and MCP metadata.
- Release notes and binaries record the exact tested source SHA. Each numbered release is marked GitHub **latest**, so `/releases/latest/download/<asset>` resolves to the newest successful release without any mutable `latest` git tag.

## Native Release Assets

Download latest (recommended for stable) or an exact version:

```bash
# Latest stable release
curl -fL -O https://github.com/Masih-Awam/Masih-Awam-Workspace/releases/latest/download/mawam_linux_amd64
curl -fL -O https://github.com/Masih-Awam/Masih-Awam-Workspace/releases/latest/download/checksums.txt

# Exact version example: v0.1.0
curl -fL -O https://github.com/Masih-Awam/Masih-Awam-Workspace/releases/download/v0.1.0/mawam_linux_amd64
curl -fL -O https://github.com/Masih-Awam/Masih-Awam-Workspace/releases/download/v0.1.0/checksums.txt

sha256sum -c checksums.txt   # macOS: shasum -a 256 -c checksums.txt
chmod +x mawam_linux_amd64
./mawam_linux_amd64 version
./mawam_linux_amd64 doctor --json
./mawam_linux_amd64 start --open
```

| Asset | Platform |
| --- | --- |
| `mawam_linux_amd64` | Linux x64 |
| `mawam_windows_amd64.exe` | Windows x64 |
| `mawam_darwin_amd64` | Intel macOS x64 |
| `checksums.txt` | Real SHA-256 manifest for the three assets above |

- **Windows:** download and run `mawam_windows_amd64.exe` (`Get-FileHash -Algorithm SHA256` to verify). The Windows CLI runs natively, but native Windows is **not** a native Workspace project sandbox: OS-level workload sandboxing and sandbox Node.js provisioning require Linux/macOS (WSL2 recommended).
- **macOS:** the release target is Intel macOS (`darwin/amd64`), built and smoke-verified on an Intel x64 runner. Apple Silicon (ARM64) is not part of this release.
- **Linux:** OS sandbox requires `bwrap` or Landlock; `mawam doctor --json` reports the active driver.
- **Not in scope:** ARM64 builds/emulation, code signing/notarization, Docker-only distribution, or npm registry publication.

## Publication Safety & Failure/Retry Behavior

```mermaid
sequenceDiagram
  participant W as Workflow run
  participant GH as GitHub API
  participant M as main
  W->>W: verify ref == refs/heads/main
  W->>GH: list tags + releases; run-ID marker rerun verifies existing release only
  W->>GH: recompute plan; require target is next patch for fresh dispatch
  W->>M: recheck origin/main == tested SHA before staging
  W->>GH: delete stale drafts, create marker draft, upload 3 binaries + checksums.txt
  W->>GH: download uploaded bytes, verify inventory + SHA-256
  W->>M: recheck origin/main immediately before public PATCH
  W->>GH: PATCH draft -> public, make_latest=true
  W->>GH: verify release/tag SHA/latest; on PATCH/verify error reconcile release state
```

- **Global serialization:** publication uses concurrency group `mawam-release-publish` with `cancel-in-progress: false`; main workflow runs are also serialized per ref. Concurrent main runs cannot create duplicate versions — a run whose resolved target became stale fails safely and a fresh dispatch resolves the next patch.
- **Stale main protection:** publication verifies `origin/main` equals the tested workflow SHA before staging and again immediately before the public `PATCH`. If `main` advances while assets upload, publication aborts before `PATCH`, leaving only a draft with no public tag and no `latest` change.
- **Fresh dispatch vs rerun:** each release body stores the workflow run ID + revision marker. Resolution happens before build/version injection, so rerunning the whole workflow resolves the original version and verifies the immutable release instead of creating the next patch. A new dispatch always resolves a new patch version.
- **Partial failure:** uploads happen only to a GitHub draft release. Pre-publication failures (checks, build, smoke, upload, draft verification, or late `main` drift) leave only a draft; the next retry deletes/recreates the draft and re-verifies every byte before publishing. Published tags/releases are never overwritten.
- **Publication finalization & reconciliation:** a failed upload is reported as an unpublished draft. A `PATCH` error after the request was sent is reconciled by re-reading the release: if still draft it stays safely unpublished; if already public, the release/assets/tag/latest are verified and a valid public release is reported as reconciled without republishing. A verification failure after a successful public `PATCH` is explicitly reported as **public** (never as a draft); a rerun resolves the same run-marker version and verifies the existing public release without incrementing the version, overwriting the tag, or moving `latest` backward.
- **Failed checks/builds:** no tag, draft release, or version increment is created.
- **Token permissions:** top-level `contents: read`; `Report Required Commit Status` adds only `statuses: write`; only `Publish AMD64 CLI Release` grants `contents: write`.
- **Checksums:** `checksums.txt` contains real lowercase SHA-256 digests of the three assets; placeholders and all-zero digests are rejected by the release helpers and CLI installer.

## Installer Trust Boundary & npm Wrapper

- `cli/bin/install.mjs` derives `CLI_VERSION` from `cli/package.json` (no hard-coded version drift) and maps only Linux/macOS/Windows **AMD64 (x64)** release assets.
- `cli/release-checksums.json` ships empty until a real staged package is built with actual SHA-256 digests for a specific version; it contains no placeholder or ARM64 entries.
- Downloaded binaries are verified only against trusted bundled metadata or explicitly provided caller checksums — never against an unauthenticated remote `checksums.txt` fetched from the same release origin. Placeholder/zero digests are always rejected.
- No npm registry publication or registry credentials are automated. If a future authorized step stages an npm wrapper package, it must inject the release version and actual bundled manifest in staging and verify installation before distribution.

## Branch Protection & Required-Check Bootstrap Sequence

Protected `main` keeps both active rulesets: `Protect main (non-bypassable)` (`id: 29077342`, required checks `Frontend Fast Check` + `Backend Fast Check` from GitHub Actions `integration_id: 15368`, strict up-to-date) and `Require PR approval (owner PR-only bypass)` (`id: 29078727`, 1 approval). Rulesets are not modified by contributors.

**Source/context compatibility:** the two explicit commit status contexts exactly match the required contexts. The ruleset currently pins `integration_id: 15368` (GitHub Actions app); `GITHUB_TOKEN` inside an Actions workflow with `statuses: write` posts commit statuses under the GitHub Actions app identity, which is the expected source for those required checks. Commit statuses are not attached to check suites, avoiding the `workflow_dispatch` job-check and `GITHUB_TOKEN` check-run "Expected" problems documented by GitHub.

**Owner-authoritative bootstrap sequence (no automatic triggers):**

1. Only after independent implementation approval and an explicit owner request for final verification/CI, ensure the release PR head `dev` is the exact candidate SHA and up to date with `main` (strict up-to-date).
2. Owner runs `gh workflow run ci.yml --repo Masih-Awam/Masih-Awam-Workspace --ref dev` while `dev` is at that exact candidate SHA. `github.sha` is the tested commit; if `dev` moves, statuses belong to the old SHA and a new authorized dispatch is required for the new head.
3. All validation/build jobs must succeed; `Report Required Commit Status` then posts `Frontend Fast Check` and `Backend Fast Check` commit statuses to that exact SHA. On failure it posts failure statuses and exits non-zero.
4. In the PR checks/merge box, the owner verifies both required check names are satisfied by the reported commit statuses (not "Expected"/waiting) and that the branch is up to date before merging after `REVIEWER — APPROVED`.
5. **Remaining owner action only if GitHub rejects the source:** if the merge box reports an unexpected source for these contexts, the owner must update ruleset `29077342` to accept the GitHub Actions commit-status source (or remove the stale pinned integration for those two contexts) after verifying the status is genuinely from this workflow. Never disable required checks, bypass protections, enable `push`/`pull_request` triggers, fake passing statuses, or mutate rulesets without explicit owner approval.
