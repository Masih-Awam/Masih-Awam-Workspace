# CI, Native Desktop/CLI Releases & Patch Versioning

One manually dispatched workflow owns all actual checks and AMD64 native desktop/CLI releases. Pushes, pull requests, merges, tags, schedules, and other workflows never trigger it. Merging into `main` is review-gated and does not require mandatory pre-merge CI; the owner-authorized manual workflow on `main` gates release publication.

| Lane | Trigger | Compute | Output |
| --- | --- | --- | --- |
| Focused development | Routine edits / PR to `dev` | Agent-owned or local | Targeted tests/typecheck + independent review; merge does not require CI |
| Explicit project publication/verification | User requests publish/verify for a Workspace project | Project sandbox verifier or server-owned verify pipeline | Project receipt/artifact only; coverage is diagnostic, publication is manual-only |
| Repository CI & Release | Owner explicitly authorizes manual `workflow_dispatch` | GitHub-hosted runners | Checks + six AMD64 assets + optional patch release on `main` |

**Availability (validated 2026-12-29):** the latest published release is `v0.1.0` with three CLI binaries (`mawam_linux_amd64`, `mawam_windows_amd64.exe`, `mawam_darwin_amd64`) plus `checksums.txt`; **no desktop packages are published yet**. The six-asset contract below is the release contract produced by the current workflow once a fresh `main` dispatch succeeds.

```mermaid
flowchart TD
  F["Focused development verification"] --> R["Independent REVIEWER — APPROVED for exact SHA"]
  R --> M["PR merge dev -> main (no mandatory pre-merge CI)"]
  M --> W["Owner-authorized workflow_dispatch on main"]
  W --> V["Resolve version: reuse run-ID marker release if rerun, else next patch"]
  W --> Q["All actual CI checks (frontend, backend, security, DB, E2E)"]
  V --> A["Build/verify six AMD64 assets (CLI + Wails desktop packages) + overwrite-safe artifacts"]
  Q --> A
  A --> P{"All checks, builds, and assets passed?"}
  P -- No --> X["Stop: no tag, draft, or release"]
  P -- Yes --> S["Draft stage -> verify uploaded six assets/bytes/checksums"]
  S --> M2["Recheck origin/main immediately before public PATCH"]
  M2 --> V2["Publish release/tag/latest or reconcile public failure"]
```

## Workflow Entry Point

- **Only workflow:** [`.github/workflows/ci.yml`](../.github/workflows/ci.yml)
- **Only trigger:** `workflow_dispatch`. There is no `push`, `pull_request`, `schedule`, `tag`, `release`, `repository_dispatch`, or indirect automatic dispatch.
- **Agents:** Never dispatch, rerun, or enable automatic CI unless the owner explicitly requests that specific run. Independent implementation approval does **not** authorize CI. See [AGENTS.md](../AGENTS.md) §0/§3/§6 and [CONTRIBUTING.md](../CONTRIBUTING.md) §7.
- **Canonical branches:** development lands on `dev` in canonical `Masih-Awam/Masih-Awam-Workspace`; reviewed PRs merge `dev` → `main` without mandatory CI; only an owner-authorized manual `main` dispatch runs checks and publishes releases.
- **No required status checks:** protected `main` keeps PR/deletion/non-fast-forward protection without `required_status_checks`; the workflow has no status reporter and does not request `statuses: write`.
- **Runners:** GitHub-hosted runners only — never a Workspace project sandbox or owner infrastructure.

### Owner Dispatch Commands

Run only when the owner explicitly authorizes that CI run:

```bash
# Optional validation-only check on dev: all checks + build/smoke, never publishes (not required for merge)
gh workflow run ci.yml --repo Masih-Awam/Masih-Awam-Workspace --ref dev

# Release from canonical protected main: all checks + build/smoke + automatic patch release only if every gate passes
gh workflow run ci.yml --repo Masih-Awam/Masih-Awam-Workspace --ref main
```

## Preserved Check Set & Release Gates

The workflow preserves every actual validation job, release dependency, and artifact verification gate. `Frontend Fast Check` and `Backend Fast Check` remain job names only; they are not required branch status checks.

| Job | Covers |
| --- | --- |
| `Frontend Fast Check` | `apps/` test/lint/build, `web/` lint/build/test, CLI + release helper tests, skill sync diff, 800-line max-lines gate; uploads shared `frontend-app-dist` artifact with `overwrite: true` |
| `Backend Fast Check` | Root Go fmt/vet/golangci-lint/race tests, unified binary build with injected version/revision, version + doctor smoke, plus nested `backend/cmd/mawam-desktop` Wails-module gofmt, vet, focused race tests under `-tags production,gtk3` |
| `Release Security Gates` | `npm audit` for `apps/` and `web/`, root `govulncheck ./...`, and nested Wails desktop module `govulncheck -tags=production,gtk3 ./...` |
| `Connector SQLite` / `Connector PostgreSQL 17` / `Connector MySQL 8.4` / `Connector MariaDB 11` | Live connector race tests |
| `E2E App -> Sandbox -> DB Smoke` | Live app → sandbox → four-database connectivity smoke |
| `Build & Verify AMD64 CLI & Desktop (linux/windows/darwin)` | Builds each pure-Go `CGO_ENABLED=0` CLI executable, runs existing version/help/doctor/embedded-UI/server smoke, then installs native desktop build deps only for desktop steps (GTK3/WebKitGTK 4.1 + Xvfb on Ubuntu, NSIS 3.10 on Windows, Intel macOS toolchain), installs pinned Wails v3.2.0, builds/packages the desktop asset containing the matching CLI, verifies package contents/bundled CLI/architecture, then runs the same meaningful native desktop smoke on every OS: Linux under Xvfb, Windows in an interactive desktop session, macOS in an Aqua session. Each launch extracts/installs the real package, starts the native GUI, verifies embedded Studio SPA/health, probes a real native window, closes via controlled shutdown, verifies owned-daemon cleanup, and runs the native security fixture (policy-blocked untrusted top navigation/popups/redirects, preview-frame bridge isolation, external-browser handoff, download/file-input surface). A non-interactive Windows/macOS runner fails the job instead of publishing unverified desktop targets; both assets per OS upload with `overwrite: true` |
| `Publish AMD64 Desktop + CLI Release` | Main-only; globally serialized publication depending on every validation/build job; publishes only after all checks and all six assets + checksums pass verification |

Validation-only `dev` dispatches run the same checks and build/smoke jobs with version `0.0.0-dev`, but the publish job is skipped. Only a `main` dispatch can publish.

Release security gates also verify reviewed upstream provenance (signed Node.js `SHASUMS256.txt`, Rust Analyzer published release digests, pinned Chrome for Testing size/hash/generation metadata, gopls `sum.golang.org`/mirrored module consistency and `govulncheck`, and npm lock audits). Native release build jobs run the packaged multicall connector/SQLite fixture on all three OS targets, assert truthful unsupported managed-toolchain capability on Windows, and run real AMD64 managed provisioning smoke for all five targets on Linux (requiring the isolated apt/dpkg Chromium sysroot) and Intel macOS.

### Review-First Merge & Release Gate Policy

- **Merge gate:** merge to `main` requires a pull request and an independent `REVIEWER — APPROVED` comment for the exact head SHA after focused development verification. Mandatory pre-merge CI, a `dev` validation dispatch, duplicate full local suites, and required status checks are **not** part of the merge gate.
- **No status reporter:** the workflow has no `Report Required Commit Status` job or helper, posts no commit statuses, and requests no `statuses: write` permission. Top-level permissions remain `contents: read`; only `Publish AMD64 Desktop + CLI Release` adds `contents: write`.
- **Release gate:** every actual validation job, build/smoke verification, artifact digest check, and publication check remains enforced inside the single manual workflow. The publish job depends on all validation/build jobs and runs only for `refs/heads/main`; any check, build, smoke, upload, or verification failure prevents a tag, public release, or version advance.
- **Optional local/dev work:** full local quality gates and a `dev` validation dispatch remain available only on explicit owner request; they are never mandatory pre-merge blockers.

### Attempt-Safe Artifact Retry Behavior

- All `actions/upload-artifact@v7` steps use static run-scoped names (`frontend-app-dist`, `release-linux`, `release-windows`, `release-darwin` (two files each: raw CLI + desktop package)) with `overwrite: true`. On a whole or partial rerun of the same workflow run, uploading replaces any existing same-name artifact (old artifact is deleted and a new artifact ID is created) rather than colliding or appending.
- `publish-release` downloads the exact three release artifact names (containing all six assets) with `digest-mismatch: error`; no `release-*` wildcard or `merge-multiple` selection is used.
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

Releases publish exactly **six AMD64 assets plus `checksums.txt`** with the same version, revision and embedded Studio SPA:

| OS (AMD64/x64) | Standalone CLI (unchanged names) | Desktop package |
| --- | --- | --- |
| Windows x64 | `mawam_windows_amd64.exe` | `mawam_windows_amd64_setup.exe` (per-user NSIS installer, WebView2 Evergreen check; bundled CLI) |
| Linux x64 | `mawam_linux_amd64` | `mawam_linux_amd64.AppImage` (GTK3/WebKitGTK 4.1, desktop entry/icon, bundled CLI via `AppImage cli ...`) |
| Intel macOS x64 | `mawam_darwin_amd64` | `mawam_darwin_amd64.dmg` containing `Masih Awam Workspace.app` with bundled `Contents/MacOS/mawam` |

Download one asset and `checksums.txt` from the **same pinned release tag** (avoid mixing `/latest/` redirects), then verify only the downloaded filename against its single unambiguous manifest entry using the canonical fail-closed recipe in [docs/cli-and-env.md](cli-and-env.md#verify-a-downloaded-release-asset). The recipe covers Linux `sha256sum`, Intel macOS `shasum -a 256`, and Windows PowerShell `Get-FileHash`; it verifies before `chmod`/execution, does not download other platforms just to run a whole-manifest check, and fails closed on missing, duplicate, invalid, or mismatched entries.

For the current published `v0.1.0` release, select `ASSET=mawam_linux_amd64` on Linux, `mawam_darwin_amd64` on Intel macOS, or `mawam_windows_amd64.exe` on Windows; desktop packages follow the same recipe with their published asset name once a release includes them (verify availability with `gh release view --repo Masih-Awam/Masih-Awam-Workspace --json assets`). Comparing against a manifest from the same release origin detects corruption/truncation, **not independent publisher authentication**.

- **Windows:** setup installs a Start Menu desktop launcher and bundled `mawam.exe` (explicit path documented; PATH is not silently changed); uninstall preserves user data. Unsigned (SmartScreen warning). WebView2 Evergreen Runtime is required and the installer detects it with an actionable remediation link. Native Windows is **not** a native Workspace project sandbox: use WSL2 for sandbox workloads (GUI launch does not require WSL2).
- **macOS:** Intel x64 only (`darwin/amd64`), macOS 12+, unsigned (Gatekeeper right-click Open). Apple Silicon/ARM64 is out of scope.
- **Linux:** AppImage baseline x86-64 GTK3/WebKitGTK 4.1; use FUSE or documented `APPIMAGE_EXTRACT_AND_RUN=1`/`--appimage-extract`. OS sandbox requires `bwrap`/Landlock (`mawam doctor --json` reports the driver). Not every distro is claimed.
- **Historical/current releases:** published releases are immutable. Existing historical `v0.1.0` (three CLI assets + `checksums.txt`, identified by its CLI-only release notes body rather than a version-string hard-code) remains valid for legacy verification; every release produced by the current notes template — including a possible first `v0.1.0` when no stable tag exists — requires all six assets + `checksums.txt` and rejects missing/extra/empty/tampered files, wrong architecture or invalid package envelopes. No desktop download should be advertised as available until a published release actually contains it.
- **Packaging tools pinned:** Wails `v3.2.0`, `linuxdeploy` `1-alpha-20251107-1`, `appimagetool` `1.9.1`, Wails v3.2.0 GTK plugin script; Windows NSIS 3.10; macOS `hdiutil`/`codesign`. Scripts: `scripts/desktop/package.mjs`, `scripts/release/desktop-smoke.mjs`, `scripts/desktop/native-smoke.mjs`.
- **Native smoke honesty:** the same `native-smoke.mjs` contract runs on all three OS runners: it extracts/installs the shipped package, requires a real interactive GUI session, checks a native window, controlled shutdown/owned-daemon cleanup, and the native navigation/bridge/preview/download-input fixture. If Windows or macOS hosted runners lack an interactive session, the job fails closed and publication is blocked rather than claiming unverified GUI launch. OS file-picker/save-dialog interaction and real provider login remain separate manual/runner limitations reported in the issue handoff.
- **Not in scope:** ARM64 builds/emulation, signing/notarization, extra MSI/DEB/RPM packages, store publication, auto-update, Docker-only distribution, or npm registry publication.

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
  W->>GH: delete stale drafts, create marker draft, upload 6 binaries/packages + checksums.txt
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
- **Token permissions:** top-level `contents: read`; only `Publish AMD64 Desktop + CLI Release` grants `contents: write`. There is no `statuses: write` permission or commit-status reporter.
- **Checksums:** `checksums.txt` contains real lowercase SHA-256 digests of every released asset (six in the current contract; three CLI assets in historical `v0.1.0`); placeholders and all-zero digests are rejected by the release helpers and CLI installer (CLI installer metadata keeps the raw three-asset trust boundary).

## Installer Trust Boundary & npm Wrapper

- `cli/bin/install.mjs` derives `CLI_VERSION` from `cli/package.json` (no hard-coded version drift) and maps only Linux/macOS/Windows **AMD64 (x64)** release assets.
- `cli/release-checksums.json` ships empty until a real staged package is built with actual SHA-256 digests for a specific version; it contains no placeholder or ARM64 entries.
- **CLI installer/npm wrapper trust boundary:** automated installer verification uses trusted bundled metadata or explicitly provided caller checksums — never the release-origin `checksums.txt` fetched alongside the binary. The manual download recipe above performs a corruption check only, not independent publisher authentication. Placeholder/zero digests are always rejected.
- No npm registry publication or registry credentials are automated. If a future authorized step stages an npm wrapper package, it must inject the release version and actual bundled manifest in staging and verify installation before distribution.

## Branch Protection & Merge/Release Flow

Protected `main` keeps both active rulesets: `Protect main (non-bypassable)` (`id: 29077342`) and `Require PR approval (owner PR-only bypass)` (`id: 29078727`, 1 approval). Contributors never mutate rulesets; full normative rules live in [AGENTS.md](../AGENTS.md) §0 and [CONTRIBUTING.md](../CONTRIBUTING.md) §2.

| Ruleset | Enforces | Notes |
| --- | --- | --- |
| `Protect main (non-bypassable)` (`29077342`) | PR-only merging, review-thread resolution, no deletion, no force-push | Owner policy removed `required_status_checks`; no strict up-to-date required-check gate or status reporter |
| `Require PR approval (owner PR-only bypass)` (`29078727`) | 1 approving review | Narrow Repository Admin (`actor_id: 5`) `bypass_mode: "pull_request"` for owner PRs after independent exact-SHA approval; external PRs need formal GitHub approval |

**Owner-authorized merge and release flow (no automatic triggers):**

1. Complete focused development verification on `dev`, post the `CONTRIBUTOR` handoff, and obtain independent `REVIEWER — APPROVED` for the exact head SHA. Optional owner-requested full local gates or `dev` validation dispatch are never mandatory merge blockers.
2. Merge the reviewed PR (`dev` → `main`) through required PR protection without mandatory CI.
3. Only when the owner explicitly authorizes that specific run, dispatch the single manual workflow on `main`: `gh workflow run ci.yml --repo Masih-Awam/Masih-Awam-Workspace --ref main`.
4. The workflow runs every validation job, builds and smoke-verifies the six AMD64 assets, stages a draft, verifies bytes/checksums, rechecks `main`, and publishes as latest only if every check, build, and asset passes. Failures stop without a tag/release; drafts retry safely; published releases are immutable.
5. Verify workflow/release/tag/latest evidence. Never add required status checks, post fake statuses, enable automatic triggers, bypass reviews, or mutate rulesets without explicit owner approval.

```bash
gh api repos/Masih-Awam/Masih-Awam-Workspace/rulesets
gh api repos/Masih-Awam/Masih-Awam-Workspace/rules/branches/main
```
