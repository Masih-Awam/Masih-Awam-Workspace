# Dependency Provisioning, Operations & Recovery

Workspace Settings is the single UI for Workspace-managed database connectors, toolchains, language servers and video dependencies. Project screens keep their local draft/connection/editor state and link to the relevant Settings item instead of hosting installers. The **Installation Activity** panel shows only the latest operation for the selected tab (active operation if one exists, otherwise the newest record); earlier operation history remains persisted and queryable through the bounded API history.

```mermaid
flowchart LR
  UI["Project screen / Account menu"] -->|"Open Settings with tab + item + profiles"| S["One Workspace Settings dialog"]
  S --> DB["Databases"]
  S --> TC["Toolchains & LSP"]
  DB --> OP["POST /api/v1/dependencies/operations"]
  TC --> OP
  OP --> M["Go sandboxd operation manager"]
  M --> C["Reviewed catalog + platform/prerequisite checks"]
  C --> ST["Staging + checksum + isolated health check"]
  ST --> A["Atomic activation + persisted verified state"]
  M --> L["Bounded events + sanitized logs"]
  CLI["Existing CLI / MCP / connector endpoints"] --> M
```

## Reviewed Catalog & Provenance

All targets are exact, server-owned, pinned in code, and never read from the browser. No floating `latest` version is an install target. Updating a target requires a reviewed manifest change with upstream release/security evidence.

| Component | Reviewed target | Source / integrity | Prerequisites |
| --- | --- | --- | --- |
| Node.js | `26.15.1` | Official `nodejs.org/dist/v26.15.1` archives for the selected OS/arch with SHA-256 digests recorded in `toolchain_manifest.go`; reviewed profile lockfiles in `internal/toolchain/lockfiles/`. npm `ci --ignore-scripts` under managed Node, controlled HOME/TMP/cache and OS isolation. | Linux or Intel macOS; strict OS sandbox policy when required. |
| Rust Analyzer | Release `2026-12-21`, binary `0.3.3162` | `rust-lang/rust-analyzer` GitHub release asset plus SHA-256 digest from the exact tag asset API; probe normalizes `0.3.3162-standalone` and rejects date tags. | `rustc`/`cargo` compatible toolchain and Rust `rust-src` standard library. |
| TypeScript LSP | `typescript-language-server@4.3.3` + `typescript@5.8.3` | Checked-in `internal/sandboxd/manifests/ts-lsp/package.json` and `package-lock.json` with integrity for every dependency; staged with managed Node `npm ci --ignore-scripts`; health check runs managed LSP `initialize`, TypeScript diagnostic, `shutdown`. | Managed Node.js toolchain. |
| Go LSP (`gopls`) | `golang.org/x/tools/gopls@v0.25.0` | Checked-in `internal/sandboxd/manifests/gopls/go.mod` + `go.sum` (mirrored by `go generate ./internal/sandboxd`), fetched through `https://proxy.golang.org` with `GOSUMDB=sum.golang.org` and `GOTOOLCHAIN=local`, offline `go mod verify` and offline build under network-isolated staging. | A verified Go compiler `>= 1.27.0` already on the host or remote sandbox, resolved from explicit `MAWAM_GO_BIN` or reviewed canonical GOROOT paths (never arbitrary `PATH`), with non-group/world-writable binary/GOROOT and stable SHA-256 identity (`MAWAM_GO_BIN_SHA256` optional pin). Workspace exposes missing/invalid prerequisites; it never downloads an unverified Go compiler. |
| Video renderer | `remotion`/`@remotion/renderer`/`@remotion/cli` `4.0.551`, `playwright-core` `1.66.1`, Chrome Headless Shell `158.0.8127.2` | Checked-in `manifests/video/package.json` + `package-lock.json`; reviewed Chrome for Testing archive URL, size and SHA-256 in `toolchain_manifest.go`; real tiny render fixture with Chromium, Playwright, bundled FFmpeg/FFprobe, font/form HTML, and audio/video metadata before activation. | Managed Node.js; on Linux either apt/dpkg authenticated sysroot download (no sudo/system changes) or verified host libraries; macOS uses host frameworks. Blocked with a precise reason when unavailable. |

Database connectors are native Go drivers compiled into the packaged CLI (`_connector <engine> --info` / JSON stdin protocol): `sqlite` (`go-sqlite`), `postgres` (`pgx`), `mysql`/`mariadb` (`go-sql-driver/mysql`). SQLite uses the embedded driver and requires no external database server; PostgreSQL/MySQL/MariaDB driver availability does not install a database server. `SANDBOX_BUNDLE_DIR` supports reviewed external bundles with stage-copy, SHA-256, identity probe and rollback. Packaged multicall startup verifies the actual CLI executable path (not a launcher), fixed internal arguments, executable hash, and bounded `--info` output.

## Operations API (Headless/CLI Compatible)

Routes are authenticated session APIs and use the existing `sameOriginJSON` guard for mutations:

| Method & path | Behavior |
| --- | --- |
| `POST /api/v1/dependencies/operations` | Body: `{ kind: "connector"\|"toolchain", targetId, action: "install"\|"update"\|"repair", profiles?: string[] }`. Returns `202` + operation and `Location`. Identical in-flight requests from the same signed-in actor deduplicate; conflicting/different-actor requests return `409`; targets/actions/profiles are validated against the reviewed catalog. |
| `GET /api/v1/dependencies/operations?kind=&targetId=&limit=` | Bounded history summaries, newest first (default 20, max 50), private to the signed-in actor. Inventory remains shared; the Settings UI intentionally displays only the latest activity row while full bounded history stays available here. |
| `GET /api/v1/dependencies/operations/{id}?after=<sequence>` | Operation state, measured progress when known, typed error and incremental events after the sequence cursor. Operations owned by another actor return `404 operation_not_found`. |
| `POST /api/v1/dependencies/operations/{id}/retry` | Creates a linked retry for a failed/blocked/interrupted retryable operation owned by the signed-in actor with the same normalized target/action/profiles. Never retries by fetching history. |

Existing connector/toolchain install/skip endpoints and CLI/MCP callers share the same underlying service. Errors are RFC 9457 Problem Details with stable `code`, safe `detail`/`remediation`, `phase`, `retryable`, `targetId`, optional `operationId`, and legacy `error` slugs for existing clients. Typed errors cross the local and remote sandbox boundary.

Real phases include `preflight`, `resolve`, `source`, `download`, `checksum`, `extract`, `dependency_install`, `health_check`, `activation`, `persist`, and `rollback` only when actually executed. Builtin connector operations never report download/extract.

## Persistence, Logs & Recovery

- Operation state is stored atomically at `<state>/sandbox/dependency-operations.json` with owner-only permissions (mode `0600`); retention keeps at most the last 20 terminal operations and 7 days. Active operations are bounded (max 2 concurrent, bounded queue). Historical records remain in this store/API even though the Settings panel presents only the latest operation activity.
- Per-operation logs and structured error messages/remediation are redacted (Authorization/Bearer, tokens, cookies, passwords, DSN credentials), terminal escapes/control characters are stripped, and retained output is capped at **64 KiB per operation** with an explicit truncation marker. Logs stay in the state directory and are never sent to external telemetry or written to browser storage.
- Operation history is scoped to the authenticated actor (`actorId`, sent on the internal remote-sandbox boundary via `X-Mawam-Dependency-Actor`); connector/toolchain inventory remains shared. Logout or an account switch clears cached inventory, operations, event cursors, and Settings state in the browser.
- Graceful HTTP/daemon shutdown cancels active operations (including contained subprocess groups), marks queued and active work `interrupted`, drains workers, and persists the result. Closing Settings or reloading does not cancel operations; reopening reads server state and events. On Workspace restart, incomplete operations are marked `interrupted` with a retryable error; staged temporary directories and interrupted swaps are reconciled without deleting the last healthy committed revision.
- Activation is transactional: downloads/builds/health checks run in staging (with network-isolated offline build and LSP probes), old healthy directories/connector copies are preserved until metadata commit, and metadata-save failure rolls back activation. A failed rollback returns `rollback_failed`, preserves the healthy backup, and startup reconciliation restores it on the next start; backups are removed only after verified commit.
- Normal provisioning and LSP health probes run under the strict OS sandbox policy by default (no degraded fallback); explicit `WORKLOAD_ALLOW_UNSAFE_BASIC=true` or `WORKLOAD_REQUIRE_OS_SANDBOX=false` operator opt-outs are required for relaxed development mode.
- CLI daemon logs remain available via `mawam logs -f`; correlate with the operation ID from Settings/API.

## Platform Support Boundaries

- Managed toolchain/video/LSP provisioning is supported on **Linux AMD64** and **Intel macOS AMD64** where strict OS isolation and prerequisites exist. Windows desktop/CLI/builtin connectors work independently, but native Windows managed toolchains/sandbox remain unsupported; use the documented WSL2 or remote `SANDBOX_URL` setup. No new Windows isolation architecture or host fallback is claimed. ARM64 release assets are not built or verified in this release; unsupported pins fail closed with an explicit reason.
- Remote sandbox mode (`SANDBOX_URL` + token) exposes the same operation routes under `/v1/operations` and client error taxonomy. If the remote sandbox is unavailable, Settings reports `sandbox_unavailable` rather than a fake success.

## Troubleshooting

| Symptom | Cause / action |
| --- | --- |
| `trust_pin_missing` / `invalid_checksum_manifest` | Reviewed target/digest missing or manifest invalid. Update Workspace to a reviewed build; do not bypass checksum verification. |
| `checksum_mismatch` | Downloaded artifact digest differs. Retry once; if it repeats, verify upstream artifact provenance and the Workspace manifest. |
| `missing_prerequisite` | Install the documented prerequisite (Rust: `rustc`/`cargo` + `rust-src`; gopls: verified Go `>= 1.27.0` in a non-group/world-writable GOROOT or explicit `MAWAM_GO_BIN`; Linux video: apt/dpkg metadata or working host Chromium libraries) and retry. |
| `unsupported_platform` on Windows | Builtin connectors/CLI work; use WSL2 or a supported remote sandbox for managed toolchains. |
| Video renderer blocked | Inspect the operation log health stage; the install never uses `--no-sandbox`, `--disable-web-security`, floating browser downloads, or silent system package installation. |
| Settings closes/reloads during install | Reopen Workspace Settings; latest activity/log is restored from server state for the signed-in actor. Retry is offered only for retryable failed/interrupted operations. |
| Another member's operation is active | The UI shows only the latest activity (yours or shared inventory context per actor rules); history/retries are private per signed-in actor while inventory is shared. Wait for the active operation to finish and refresh Settings. |
| Earlier operation hidden after a newer one | Expected: the Settings panel shows only the latest operation; query `GET /api/v1/dependencies/operations` for bounded historical records. |
