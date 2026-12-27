# CI, Native CLI Releases & Patch Versioning

One manually dispatched workflow owns all actual checks and AMD64 native CLI releases. Pushes, pull requests, merges, tags, schedules, and other workflows never trigger it. Merging into `main` is review-gated and does not require mandatory pre-merge CI; the owner-authorized manual workflow on `main` gates release publication.

```mermaid
flowchart TD
  F["Focused development verification"] --> R["Independent REVIEWER — APPROVED for exact SHA"]
  R --> M["PR merge dev -> main (no mandatory pre-merge CI)"]
  M --> W["Owner-authorized workflow_dispatch on main"]
  W --> V["Resolve version: reuse run-ID marker release if rerun, else next patch"]
  W --> Q["All actual CI checks (frontend, backend, security, DB, E2E)"]
  V --> A["Build and verify linux/windows/darwin AMD64 + overwrite-safe artifacts"]
  Q --> A
  A --> P{"All checks, builds, and assets passed?"}
  P -- No --> X["Stop: no tag, draft, or release"]
  P -- Yes --> S["Draft stage -> verify uploaded bytes/checksums"]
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
| `Backend Fast Check` | Go fmt, vet, golangci-lint, race tests, unified binary build with injected version/revision, version + doctor smoke |
| `Release Security Gates` | `npm audit` for `apps/` and `web/`, `govulncheck ./...` |
| `Connector SQLite` / `Connector PostgreSQL 17` / `Connector MySQL 8.4` / `Connector MariaDB 11` | Live connector race tests |
| `E2E App -> Sandbox -> DB Smoke` | Live app → sandbox → four-database connectivity smoke |
| `Build & Verify AMD64 CLI (linux/windows/darwin)` | Builds each native AMD64 executable with embedded Studio UI/skills, verifies version/help/doctor/embedded UI/server smoke, uploads asset with `overwrite: true` |
| `Publish AMD64 CLI Release` | Main-only; globally serialized publication depending on every validation/build job; publishes only after all checks and all three assets pass verification |

Validation-only `dev` dispatches run the same checks and build/smoke jobs with version `0.0.0-dev`, but the publish job is skipped. Only a `main` dispatch can publish.

### Review-First Merge & Release Gate Policy

- **Merge gate:** merge to `main` requires a pull request and an independent `REVIEWER — APPROVED` comment for the exact head SHA after focused development verification. Mandatory pre-merge CI, a `dev` validation dispatch, duplicate full local suites, and required status checks are **not** part of the merge gate.
- **No status reporter:** the workflow has no `Report Required Commit Status` job or helper, posts no commit statuses, and requests no `statuses: write` permission. Top-level permissions remain `contents: read`; only `Publish AMD64 CLI Release` adds `contents: write`.
- **Release gate:** every actual validation job, build/smoke verification, artifact digest check, and publication check remains enforced inside the single manual workflow. The publish job depends on all validation/build jobs and runs only for `refs/heads/main`; any check, build, smoke, upload, or verification failure prevents a tag, public release, or version advance.
- **Optional local/dev work:** full local quality gates and a `dev` validation dispatch remain available only on explicit owner request; they are never mandatory pre-merge blockers.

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
- **Token permissions:** top-level `contents: read`; only `Publish AMD64 CLI Release` grants `contents: write`. There is no `statuses: write` permission or commit-status reporter.
- **Checksums:** `checksums.txt` contains real lowercase SHA-256 digests of the three assets; placeholders and all-zero digests are rejected by the release helpers and CLI installer.

## Installer Trust Boundary & npm Wrapper

- `cli/bin/install.mjs` derives `CLI_VERSION` from `cli/package.json` (no hard-coded version drift) and maps only Linux/macOS/Windows **AMD64 (x64)** release assets.
- `cli/release-checksums.json` ships empty until a real staged package is built with actual SHA-256 digests for a specific version; it contains no placeholder or ARM64 entries.
- Downloaded binaries are verified only against trusted bundled metadata or explicitly provided caller checksums — never against an unauthenticated remote `checksums.txt` fetched from the same release origin. Placeholder/zero digests are always rejected.
- No npm registry publication or registry credentials are automated. If a future authorized step stages an npm wrapper package, it must inject the release version and actual bundled manifest in staging and verify installation before distribution.

## Branch Protection & Merge/Release Flow

Protected `main` keeps both active rulesets: `Protect main (non-bypassable)` (`id: 29077342`) and `Require PR approval (owner PR-only bypass)` (`id: 29078727`, 1 approval). Rulesets are not modified by contributors.

- **`Protect main (non-bypassable)` (`29077342`):** Keeps PR-only merging (including review-thread resolution), deletion protection, and non-fast-forward protection for everyone (including admins/bots). Owner policy removed `required_status_checks` (`Frontend Fast Check`, `Backend Fast Check`, and strict required-check policy), so `main` merges are not blocked on CI statuses and there is no strict up-to-date required-check gate.
- **`Require PR approval (owner PR-only bypass)` (`29078727`):** Requires 1 approving review in addition to the baseline ruleset. `bypass_actors` is scoped strictly to Repository Admin (`actor_id: 5`, `actor_type: "RepositoryRole"`, `bypass_mode: "pull_request"`) so owner-authored PRs can merge after independent `REVIEWER — APPROVED` for the exact head SHA without requiring a second GitHub account. External-contributor PRs still require formal GitHub PR approval.

**Owner-authorized merge and release flow (no automatic triggers):**

1. Complete focused development verification on `dev`, post the contributor handoff, and obtain independent `REVIEWER — APPROVED` for the exact head SHA. Optional owner-requested full local gates or a `dev` validation dispatch are never mandatory merge blockers.
2. Merge the reviewed PR (`dev` → `main`) through required PR protection without mandatory CI.
3. When the owner explicitly authorizes that specific run, dispatch the single manual workflow on `main` (`gh workflow run ci.yml --repo Masih-Awam/Masih-Awam-Workspace --ref main`).
4. The workflow runs every validation job, builds and smoke-verifies the three AMD64 assets, stages a draft, verifies bytes/checksums, rechecks `main`, and publishes as latest only if every check, build, and asset passes. Any failure stops without a tag or release; drafts retry safely and published releases are immutable.
5. Verify the workflow run and release/tag/latest evidence. Never add required status checks, post fake statuses, enable automatic triggers, bypass reviews, or mutate rulesets without explicit owner approval.

Verify active rulesets anytime with:

```bash
gh api repos/Masih-Awam/Masih-Awam-Workspace/rulesets
gh api repos/Masih-Awam/Masih-Awam-Workspace/rules/branches/main
```
