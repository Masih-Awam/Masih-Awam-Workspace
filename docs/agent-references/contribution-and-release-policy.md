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
| `Build & Verify AMD64 CLI & Desktop (linux/windows/darwin)` | Pure-Go `CGO_ENABLED=0` CLI + smoke, pinned Wails `v3.2.0` desktop build/package (GTK3/WebKitGTK 4.1 + Xvfb, NSIS 3.10, Intel macOS `hdiutil`/`codesign`), `native-smoke.mjs` interactive GUI + security fixture, five-target provisioning smoke on Linux (with apt/dpkg sysroot) & macOS, native macOS/Windows runtime egress gate with `MAWAM_NATIVE_SANDBOX_REQUIRED=1` fail-not-skip behavior |
| `Publish AMD64 Desktop + CLI Release` | Main-only; serialized under `mawam-release-publish` (`cancel-in-progress: false`); depends on all validation/build jobs; generates/retains SBOM + checksums and attests before public release |

- **Attempt-safe artifacts:** `actions/upload-artifact@v7` uses static names (`frontend-app-dist`, `release-linux`, `release-windows`, `release-darwin`) with `overwrite: true`. `publish-release` downloads the exact three release artifacts with `digest-mismatch: error` (no wildcards or `merge-multiple`).
- **Versioning & run marker:** Tags are `vMAJOR.MINOR.PATCH` (first `v0.1.0`, next patch + 1). Release body records `<!-- mawam-release run=<run_id> revision=<sha> -->`. Same-run reruns pin and verify the original version/tag without incrementing or moving `latest` backward; conflicting tag for same run ID + revision fails with `run-marker-version-mismatch`. No version-bump commits are pushed to `main`; version/SHA are injected via `-ldflags` into `backend/internal/buildinfo`.
- **Stale `main` & draft reconciliation:** `origin/main` is rechecked against the tested SHA before staging and immediately before public `PATCH`. Pre-publication failures leave only a draft. A `PATCH` error is reconciled by re-reading the release; verification failures after a successful public `PATCH` report **public** (never draft). Draft cleanup only removes drafts carrying the exact current run marker/revision; foreign or markerless drafts fail as conflict and are never deleted. The target tag is rechecked immediately before public `PATCH` and publication aborts if it appeared concurrently at another commit.
- **Immutable releases policy (actual vs intended):** GitHub immutable releases were verified **disabled** for this repository on 2026-12-31 (`immutable-releases.enabled=false`). The workflow `GITHUB_TOKEN` has only `contents: write`, `id-token: write`, `attestations: write` and cannot query the policy endpoint, which requires repository `Administration: read`. `publish.mjs` therefore requires a dedicated repository-scoped read-only secret `MAWAM_IMMUTABLE_RELEASES_TOKEN` (fine-grained, expiring token with **only** `Administration: read` for this repository; no contents write; use shortest practical expiry and rotate/remove when unused) and calls `GET /repos/{owner}/{repo}/immutable-releases` before creating a draft. Missing token, 401, 403, 404 (disabled/unreadable), or `enabled != true` all abort before draft/public release; there is no environment-variable confirmation bypass. Owner prerequisites: enable Immutable Releases in repository settings, add the least-privilege secret, and keep it rotated/removed when unused. Contributors do not change settings or secrets. `verifyPublishedRelease` still requires `release.immutable=true` for new releases and preserves historical `v0.1.0` (three CLI assets + `checksums.txt`, identified by notes template). New template releases require all six assets + `checksums.txt`.
- **Pre-publication provenance ordering:** the publish job (1) builds SBOM from committed manifests, (2) generates `attestation-artifacts/checksums.txt` from the exact six downloaded assets, (3) uploads `release-sbom` as a retained workflow artifact (`release-sbom`, never a release asset), (4) attests the six assets plus `checksums.txt` and `sbom.cdx.json` with `actions/attest-build-provenance`, (5) **verifies** every generated attestation before publication: `gh attestation verify` for each of the 8 subjects with `--signer-workflow github.com/<repo>/.github/workflows/ci.yml`, `--source-digest $GITHUB_SHA`, `--source-ref $GITHUB_REF`, `--predicate-type https://slsa.dev/provenance/v1`, `--deny-self-hosted-runners`, then `scripts/release/verify-attestations.mjs` independently checks exact local SHA-256 subject digests, checksum-manifest asset digests, certificate source repository/owner/ref/digest/signer workflow, and SLSA workflow predicate repository/ref/path. Failure stops before publish with no draft/public release; (6) calls `publish.mjs`, which rejects a prepared checksums subject that differs from local assets and verifies uploaded bytes/re-downloads before and after public `PATCH`. Any failure leaves no public release; retries re-run verification and use the same draft/run marker rules.
- **Release SBOM scope and validation:** `scripts/release/sbom.mjs` fails closed if any required manifest is missing/malformed or contains no components. Required manifests are `apps/package-lock.json` (`workspace-app-ui`), `web/package-lock.json` (`web-landing-docs`), `backend/internal/sandboxd/manifests/ts-lsp/package-lock.json` (`managed-ts-lsp-runtime`), `backend/internal/sandboxd/manifests/video/package-lock.json` (`managed-video-runtime`), `backend/go.mod` (`workspace-server-cli`), `backend/cmd/mawam-desktop/go.mod` (`native-desktop-shell`), and `backend/internal/sandboxd/manifests/gopls/go.mod` (`managed-gopls-runtime`). Root `package.json` is workspace tooling metadata with no tracked lockfile and no shipped runtime dependency; `cli/` has no runtime npm dependencies. The SBOM inventories each manifest entry with `bom-ref`, purl, manifest SHA-256, and scope metadata; `validateReleaseSBOM` checks CycloneDX 1.6 structure, unique bom-refs, required scopes, and manifest coverage. It is a declared-manifest inventory (npm lockfile entries including dev entries; Go `require` lines, not resolved transitive module build list), explicitly excludes base OS/runtime binaries/libraries, managed toolchain binaries and system packages, root workspace tooling `package.json` (no tracked lockfile/shipped dependency) and `cli/` runtime (no npm dependencies). Schema validation checks structural/schema conformance, not completeness of shipped runtime binaries, and the inventory is not a vulnerability or license attestation; CI audit gates remain separate.
- **Action and tool pin inventory / mutable inputs:** every workflow `uses:` is pinned to a full 40-hex commit SHA with readable version comment (`actions/checkout` v7 `3d3c42e5aac5ba805825da76410c181273ba90b1`, `actions/setup-node` v7 `8fccf151e3ba8038c300f83b40c8fd1e94f9c5ce`, `actions/setup-go` v7 `d8cbb8045d7f43706b9177cceb36c1f91a6644d5`, `actions/upload-artifact` v7 `cf430e030ddbb5b0abf93d22962f4752f3646cd9`, `actions/download-artifact` v8 `9000827ccba6bdab643e8b6fd33ac0654aef8333`, `actions/attest-build-provenance` v2 `e8998f949152b193b063cb0ec769d69d929409be`, `golangci/golangci-lint-action` v9 `ba0d7d2ec06a0ea1cb5fa41b2e4a3ab91d21278a`, `dtolnay/rust-toolchain` v1 `d915a31d3cb64096b97269d1c7dd6373c82e7d31`). Runtimes/tools are version-pinned (`node-version: 26.15.1`, `go-version: 1.27.5`, golangci-lint `v2.16.0`, `govulncheck@v1.11.0`, Wails `v3.2.0`, Rust `1.101.0`, Docker service images by digest, NSIS `3.10`). Residual mutable inputs, not fully SHA-locked: `ubuntu-latest`/`windows-latest`/`macos-15-intel` runner images, apt package versions installed in build jobs, GitHub Advisory/npm audit and Go vulnerability DB responses at run time, and `go run`/`go install` module downloads relying on `go.sum`/Go checksum DB for the pinned versions. `persist-credentials: false` is set on every checkout; write permissions exist only on `publish-release`. No current-SHA GitHub workflow run exists because CI dispatch requires separate owner authorization; local focused contracts/tests are evidence only. Native runtime gates are selected by the existing manual `build-release` matrix on the existing macOS Intel and Windows runners (Windows reuses provisioned sandbox state and requires elevated `mawam sandbox-setup`); `MAWAM_NATIVE_SANDBOX_REQUIRED=1` makes missing prerequisites fail instead of skip, and they run only on owner-authorized CI dispatch.
- **Packaging pins:** Wails `v3.2.0`, `linuxdeploy` `1-alpha-20251107-1`, `appimagetool` `1.9.1`, NSIS `3.10`, `scripts/desktop/package.mjs`, `scripts/release/desktop-smoke.mjs`, `scripts/desktop/native-smoke.mjs`.
- **Installer trust boundary (`cli/`):** `cli/bin/install.mjs` derives `CLI_VERSION` from `cli/package.json` and maps AMD64 assets only. `cli/release-checksums.json` ships empty (`{}`) in-repo; staged npm packages bundle real SHA-256 digests so verification does not rely solely on the download origin. Placeholder/zero digests are always rejected. npm registry publication is manual/owner-authorized only.
