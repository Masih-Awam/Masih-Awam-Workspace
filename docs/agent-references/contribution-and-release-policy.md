# Contribution, Branch Protection & Release Policy (Agent Reference)

Detailed normative references relocated from `CONTRIBUTING.md` and `docs/ci-and-releases.md`. Canonical authority remains [`AGENTS.md`](../../AGENTS.md) §0, §3, and §6.

## 1. Protected `main` Rulesets

Contributors never mutate rulesets.

| Ruleset | ID | Enforces | Notes |
| --- | --- | --- | --- |
| `Protect main (non-bypassable)` | `29077342` | PR-only merging, review-thread resolution, no deletion, no force-push | Owner policy removed `required_status_checks`; no status reporter |
| `Require PR approval (owner PR-only bypass)` | `29078727` | 1 approving review | Narrow Repository Admin (`actor_id: 5`) `bypass_mode: "pull_request"` for owner PRs after independent exact-SHA approval; external PRs need formal GitHub approval |

```bash
gh api repos/Masih-Awam/Masih-Awam-Workspace/rulesets
gh api repos/Masih-Awam/Masih-Awam-Workspace/rules/branches/main
```

## 2. Full Local Final Gates (Explicit Owner Request Only)

Not mandatory pre-merge during focused development.

| Scope | Commands |
| --- | --- |
| `apps/` | `npm audit`, `npm run lint` (`--max-warnings 0`), `npm run build`, `npm test` |
| `web/` (if changed) | `npm audit`, `npm run lint`, `npm run build`, `npm test` |
| `cli/` | `npm --prefix cli test` |
| Root | `npm test` (full apps + CLI workspace suites) |
| `backend/` | `gofmt -l .` (empty), `go vet ./...`, `golangci-lint run`, `govulncheck ./...`, `go test -race ./...` |
| All files | Max 800 physical lines per source/test file; OWASP Top 10 review on changed code |

## 3. Issue, Handoff & Independent Review Templates

Never post secrets, credentials, raw agent reasoning, long logs, or exploitable security details in public issues.

| Order | Issue section | Required content |
| --- | --- | --- |
| 1 | **Overview** | Problem/objective and user/system impact |
| 2 | **Execution order — read first** | Dependencies, prerequisites, blockers, ordering |
| 3 | **Diagram** | Current vs expected behavior, flow, sequence, architecture, or tree |
| 4 | **Scope and technical details** | Affected modules, source permalinks, root cause/reproduction, proposed change, non-goals |
| 5 | **Acceptance criteria** | Observable behavior and regression checks |
| 6 | **Progress and verification** | Branch, commits, focused test evidence, blockers, decisions, PR link |

### Contributor Handoff Template

````markdown
CONTRIBUTOR — READY FOR REVIEW

Concise objective (1–2 sentences).

```mermaid
flowchart LR
  A["Before"] --> B["After"]
```

### 1. Overview & Implementation Details
- Affected modules/files:
- Decisions & execution order:

### 2. Verification
- Commands & observed results:
- Focused tests/typecheck; residual limitations/blockers:

### 3. Traceability
- Branch / exact commit SHA / source permalinks / PR:

### 4. Standards & References
- `<Standard/Doc (section/version)>` — why it applies.
````

### Independent Reviewer Template

````markdown
REVIEWER — APPROVED

Concise verdict.

```mermaid
flowchart LR
  A["Reviewed scope"] --> B["Verified evidence & standards"] --> C["Verdict"]
```

### Findings & Verification
- Passed / findings / blockers:
- Independently verified vs contributor-reported:

### Required Action
- Approval rationale or ordered blockers/fixes:

### References
- `<Standard/Doc (section/version)>` — why it supports the conclusion.
Reviewed PR `#<number>`, commit `<sha>`.
````

## 4. CI Workflow Jobs & Release Safety Internals

Single workflow: [`.github/workflows/ci.yml`](../../.github/workflows/ci.yml) (`workflow_dispatch` only; top-level permissions `contents: read`; only publish adds `contents: write`; no `statuses: write`).

| Job | Covers |
| --- | --- |
| `Frontend Fast Check` | `apps/` test/lint/build, `web/` lint/build/test, CLI + release helper tests, skill sync diff, 800-line gate; uploads `frontend-app-dist` (`overwrite: true`) |
| `Backend Fast Check` | Root Go fmt/vet/golangci-lint/race tests, unified binary build with injected version/revision, version + doctor smoke, nested `backend/cmd/mawam-desktop` checks (`-tags production,gtk3`) |
| `Release Security Gates` | `npm audit` (`apps/` and `web/`), root `govulncheck ./...`, nested Wails `govulncheck -tags=production,gtk3 ./...`, reviewed upstream provenance checks (Node `SHASUMS256.txt`, Rust Analyzer digests, Chrome for Testing size/hash/generation, gopls `sum.golang.org` + `govulncheck`, npm lock audits) |
| `Connector SQLite` / `PostgreSQL 17` / `MySQL 8.4` / `MariaDB 11` | Live connector race tests |
| `E2E App -> Sandbox -> DB Smoke` | Live app → sandbox → four-database connectivity smoke |
| `Build & Verify AMD64 CLI & Desktop (linux/windows/darwin)` | Pure-Go `CGO_ENABLED=0` CLI + smoke, pinned Wails `v3.2.0` desktop build/package (GTK3/WebKitGTK 4.1 + Xvfb, NSIS 3.10, Intel macOS `hdiutil`/`codesign`), `native-smoke.mjs` interactive GUI + security fixture, five-target provisioning smoke on Linux (with apt/dpkg sysroot) & macOS |
| `Publish AMD64 Desktop + CLI Release` | Main-only; serialized under `mawam-release-publish` (`cancel-in-progress: false`); depends on all validation/build jobs |

- **Attempt-safe artifacts:** `actions/upload-artifact@v7` uses static names (`frontend-app-dist`, `release-linux`, `release-windows`, `release-darwin`) with `overwrite: true`. `publish-release` downloads the exact three release artifacts with `digest-mismatch: error` (no wildcards or `merge-multiple`).
- **Versioning & run marker:** Tags are `vMAJOR.MINOR.PATCH` (first `v0.1.0`, next patch + 1). Release body records `<!-- mawam-release run=<run_id> revision=<sha> -->`. Same-run reruns pin and verify the original version/tag without incrementing or moving `latest` backward; conflicting tag for same run ID + revision fails with `run-marker-version-mismatch`. No version-bump commits are pushed to `main`; version/SHA are injected via `-ldflags` into `backend/internal/buildinfo`.
- **Stale `main` & draft reconciliation:** `origin/main` is rechecked against the tested SHA before staging and immediately before public `PATCH`. Pre-publication failures leave only a draft. A `PATCH` error is reconciled by re-reading the release; verification failures after a successful public `PATCH` report **public** (never draft). Draft cleanup only removes drafts carrying the exact current run marker/revision; foreign or markerless drafts fail as conflict and are never deleted. The target tag is rechecked immediately before public `PATCH` and publication aborts if it appeared concurrently at another commit.
- **Immutable releases policy (actual vs intended):** GitHub immutable releases were verified **disabled** for this repository on 2026-12-31 (`immutable-releases.enabled=false`). The publisher fails closed unless the repository policy API reports `enabled=true`; an owner must enable Immutable Releases in repository settings before the next publication. `verifyPublishedRelease` requires `release.immutable=true` for new releases while preserving historical `v0.1.0` (three CLI assets + `checksums.txt`, identified by notes template, created before the policy). New template releases require all six assets + `checksums.txt`.
- **Packaging pins:** Wails `v3.2.0`, `linuxdeploy` `1-alpha-20251107-1`, `appimagetool` `1.9.1`, NSIS `3.10`, `scripts/desktop/package.mjs`, `scripts/release/desktop-smoke.mjs`, `scripts/desktop/native-smoke.mjs`.
- **Installer trust boundary (`cli/`):** `cli/bin/install.mjs` derives `CLI_VERSION` from `cli/package.json` and maps AMD64 assets only. `cli/release-checksums.json` ships empty (`{}`) in-repo; staged npm packages bundle real SHA-256 digests so verification does not rely solely on the download origin. Placeholder/zero digests are always rejected. npm registry publication is manual/owner-authorized only.
