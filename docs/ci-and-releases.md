# CI, Native CLI Releases & Patch Versioning

One manually dispatched workflow owns all checks and AMD64 native CLI releases. Pushes, pull requests, merges, tags, schedules, and other workflows never trigger it.

```mermaid
flowchart TD
  M["Owner-authorized workflow_dispatch"] --> Q["All CI checks (frontend, backend, security, DB, E2E)"]
  Q --> P{"All required checks pass?"}
  P -- No --> X["Stop: no tag or release"]
  P -- Yes --> B{"Dispatch ref is protected main?"}
  B -- No --> V["Validation only (dev build uses 0.0.0-dev)"]
  B -- Yes --> N["Resolve next patch from highest valid stable tag"]
  N --> A["Build and verify linux/windows/darwin AMD64"]
  A --> C["SHA-256 checksums.txt + draft release staging"]
  C --> V2["Verify uploaded bytes, tag SHA, and latest pointer"]
  V2 --> R["Publish versioned GitHub Release as latest"]
```

## Workflow Entry Point

- **Only workflow:** [`.github/workflows/ci.yml`](../.github/workflows/ci.yml)
- **Only trigger:** `workflow_dispatch`. There is no `push`, `pull_request`, `schedule`, `tag`, `release`, `repository_dispatch`, or indirect automatic dispatch.
- **Agents:** Never dispatch, rerun, or enable automatic CI unless the owner explicitly requests that specific run. Independent implementation approval does **not** authorize CI. See [AGENTS.md](../AGENTS.md) §0/§3/§6 and [CONTRIBUTING.md](../CONTRIBUTING.md) §7.
- **Runners:** GitHub-hosted runners only — never a Workspace project sandbox or owner infrastructure.

### Owner Dispatch Commands

Run only when the owner explicitly authorizes that CI run:

```bash
# Validation-only PR candidate check on dev: all checks + build/smoke, never publishes
gh workflow run ci.yml --ref dev

# Release from protected main: all checks + build/smoke + patch release automatically
gh workflow run ci.yml --ref main
```

## Preserved Check Set

Required protected-main check names remain exactly **`Frontend Fast Check`** and **`Backend Fast Check`**.

| Job | Covers |
| --- | --- |
| `Frontend Fast Check` | `apps/` test/lint/build, `web/` lint/build/test, CLI + release helper tests, skill sync diff, 800-line max-lines gate; uploads shared `frontend-app-dist` artifact |
| `Backend Fast Check` | Go fmt, vet, golangci-lint, race tests, unified binary build with injected version/revision, version + doctor smoke |
| `Release Security Gates` | `npm audit` for `apps/` and `web/`, `govulncheck ./...` |
| `Connector SQLite` / `Connector PostgreSQL 17` / `Connector MySQL 8.4` / `Connector MariaDB 11` | Live connector race tests |
| `E2E App -> Sandbox -> DB Smoke` | Live app → sandbox → four-database connectivity smoke |
| `Build & Verify AMD64 CLI (linux/windows/darwin)` | Builds each native AMD64 executable with embedded Studio UI/skills, verifies version/help/doctor/embedded UI/server smoke, uploads asset |
| `Publish AMD64 CLI Release` | Main-only; globally serialized publication after every check and all three assets pass |

Validation-only `dev` dispatches run the same checks and build/smoke jobs with version `0.0.0-dev`, but the publish job is skipped. Only a `main` dispatch can publish.

## Versioning & Tag Rules

- Tags are `v0.1.0`, `v0.1.1`, `v0.1.2`, ... (`vMAJOR.MINOR.PATCH`).
- The next version is the highest existing valid stable tag with patch + 1; if no valid stable tag exists, the first release is `v0.1.0`.
- Commit count, dates, and run numbers are never used. Malformed tags and prereleases are ignored.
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
  W->>M: verify origin/main still equals tested SHA
  W->>GH: recompute tags + releases; require target is next patch
  W->>GH: delete any stale draft for target (never published tags)
  W->>GH: create draft release with run-ID marker + real checksums
  W->>GH: upload 3 binaries + checksums.txt
  W->>GH: download every uploaded asset and verify SHA-256
  W->>GH: publish draft, make_latest=true
  W->>GH: verify release/tag SHA + /releases/latest
```

- **Global serialization:** publication uses concurrency group `mawam-release-publish` with `cancel-in-progress: false`; main workflow runs are also serialized per ref. Concurrent main runs cannot create duplicate versions — a run whose resolved target became stale fails safely and a fresh dispatch resolves the next patch.
- **Stale main protection:** publication aborts if `origin/main` no longer equals the tested workflow SHA.
- **Fresh dispatch vs rerun:** each release body stores the workflow run ID marker. A rerun of the same successful run is idempotent and verifies the existing published release/assets/latest pointer without overwriting immutable tags. A new dispatch always resolves a new patch version.
- **Partial failure:** uploads happen only to a GitHub draft release. If checks, build, smoke, upload, or byte verification fail, no tag is published; the next retry deletes/recreates the draft and re-verifies every byte before publishing. Published tags/releases are never overwritten.
- **Failed checks/builds:** no tag, draft release, or version increment is created.
- **Token permissions:** top-level `contents: read`; only the `Publish AMD64 CLI Release` job grants `contents: write`.
- **Checksums:** `checksums.txt` contains real lowercase SHA-256 digests of the three assets; placeholders and all-zero digests are rejected by the release helpers and CLI installer.

## Installer Trust Boundary & npm Wrapper

- `cli/bin/install.mjs` derives `CLI_VERSION` from `cli/package.json` (no hard-coded version drift) and maps only Linux/macOS/Windows **AMD64 (x64)** release assets.
- `cli/release-checksums.json` ships empty until a real staged package is built with actual SHA-256 digests for a specific version; it contains no placeholder or ARM64 entries.
- Downloaded binaries are verified only against trusted bundled metadata or explicitly provided caller checksums — never against an unauthenticated remote `checksums.txt` fetched from the same release origin. Placeholder/zero digests are always rejected.
- No npm registry publication or registry credentials are automated. If a future authorized step stages an npm wrapper package, it must inject the release version and actual bundled manifest in staging and verify installation before distribution.

## Branch Protection & Known Bootstrap Constraint

Protected `main` keeps both active rulesets: `Protect main (non-bypassable)` (`id: 29077342`, required checks `Frontend Fast Check` + `Backend Fast Check`, strict up-to-date) and `Require PR approval (owner PR-only bypass)` (`id: 29078727`). CI remains manual-only: to satisfy required checks for a `main` PR, the owner must explicitly authorize a `workflow_dispatch` on the exact candidate SHA (for example `dev` validation). If strict up-to-date/required-check behavior cannot be satisfied with manual-only dispatch, report the bootstrap blocker to the owner rather than weakening branch protection or enabling automatic triggers.
