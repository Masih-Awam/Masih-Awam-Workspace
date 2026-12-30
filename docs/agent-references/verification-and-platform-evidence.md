# Verification, Provisioning & Platform Evidence (Agent Reference)

Detailed catalog pins, API contracts, desktop smoke evidence, High-Code dependency cache/limits, and trusted-verification deferred capability ledger relocated from human-facing guides.

## 1. Dependency Provisioning Catalog & API

All targets are server-owned, exact-pinned in code, and never read from the browser.

| Component | Pinned target | Source / integrity | Prerequisites |
| --- | --- | --- | --- |
| Node.js | `26.15.1` | `nodejs.org/dist/v26.15.1` SHA-256 in `toolchain_manifest.go` (Linux tar.xz, macOS tar.gz, Windows win-x64 zip); profile locks in `internal/toolchain/lockfiles/` | Linux, Intel macOS, or Windows AMD64; OS isolation (`mawam sandbox-setup` on Windows) |
| Go SDK (`go-sdk`) | `1.27.5` | Official `go.dev/dl` archives (`linux-amd64 tar.gz`, `darwin-amd64 tar.gz`, `windows-amd64 zip`) with reviewed SHA-256 pins in `internal/sandboxd/sdk_pins.go`; rationale: latest stable patch satisfying gopls `v0.25.0` minimum Go `1.27.0`; includes compiler, gofmt, full GOROOT/stdlib | Linux/macOS/Windows AMD64; OS isolation; real compile/link/test health probe |
| Rust SDK (`rust-sdk`) | `1.101.0` (dist `2026-12-24`) | Official `static.rust-lang.org` component archives (`rustc`, `cargo`, `rust-std`, `rust-src`, `rustfmt`, `clippy`) with reviewed SHA-256 pins for `x86_64-unknown-linux-gnu`, `x86_64-apple-darwin`, `x86_64-pc-windows-msvc`; Windows target documented as MSVC | Linux AMD64 (`cc`/`gcc`/`clang`), macOS AMD64 (Xcode Command Line Tools), Windows AMD64 (Visual Studio Build Tools MSVC `link.exe`) |
| Rust Analyzer (LSP) | Release `2026-12-21` (`0.3.3162`) | GitHub release asset + exact tag API SHA-256 (`.gz` Unix, Windows `.zip`) | Managed Rust SDK (`rust-sdk`) installed first; explicit `MAWAM_RUST_HOST_OVERRIDE=true` host opt-in only |
| TypeScript LSP | `typescript-language-server@4.3.3` + `typescript@5.8.3` | `internal/sandboxd/manifests/ts-lsp/package-lock.json` | Managed Node.js |
| Go LSP (`gopls`) | `golang.org/x/tools/gopls@v0.25.0` | `internal/sandboxd/manifests/gopls/go.{mod,sum}` via `sum.golang.org` + offline build against the managed Go SDK | Managed Go SDK (`go-sdk`) installed first; explicit `MAWAM_GO_BIN` (optional SHA-256) or `MAWAM_GO_HOST_OVERRIDE=true` host opt-in only; never arbitrary `PATH` |
| Video renderer | `remotion` `4.0.551`, `playwright-core` `1.66.1`, Chrome Headless Shell `158.0.8127.2` | `manifests/video/package-lock.json` + pinned Chrome SHA-256 per platform (win64 zip included) + real render fixture | Managed Node.js; Windows uses `@remotion/compositor-win32-x64-msvc` FFmpeg/FFprobe; Linux apt/dpkg sysroot or host libs |

Database connectors are multicall Go drivers inside the CLI (`_connector <engine> --info`): `sqlite` (`go-sqlite`), `postgres` (`pgx`), `mysql`/`mariadb` (`go-sql-driver/mysql`). `SANDBOX_BUNDLE_DIR` supports reviewed external bundles with stage-copy, SHA-256, identity probe, and rollback.

| Method & path | Behavior |
| --- | --- |
| `POST /api/v1/dependencies/operations` | `{ kind: "connector"\|"toolchain", targetId, action: "install"\|"update"\|"repair", profiles?: string[] }` → `202` + `Location`; same-actor dedup; `409` on conflict |
| `GET /api/v1/dependencies/operations?kind=&targetId=&limit=` | Bounded actor-private history (default 20, max 50) |
| `GET /api/v1/dependencies/operations/{id}?after=<seq>` | Operation state, measured progress, typed RFC 9457 error, incremental events (`404` across actors) |
| `POST /api/v1/dependencies/operations/{id}/retry` | Linked retry for retryable failed/blocked/interrupted op owned by actor |

- State: `<state>/sandbox/dependency-operations.json` (`0600`); max 20 terminal ops, 7 days, max 2 concurrent, **64 KiB** redacted logs/op.
- Actor scoping: `actorId` (`X-Mawam-Dependency-Actor` on remote sandbox boundary). Logout/account switch clears cached state.
- Transactional activation: network-isolated staging/health checks; backups preserved until metadata commit; `rollback_failed` triggers startup reconciliation.
- Phases: `preflight`, `resolve`, `source`, `download`, `checksum`, `extract`, `dependency_install`, `health_check`, `activation`, `persist`, `rollback`.

### Managed SDK/LSP dependency and health contract

- `go-lsp` requires `go-sdk`; `rust-lsp` requires `rust-sdk`. Listing/opening the IDE never installs anything; an LSP install without its SDK returns `missing_prerequisite` with the prerequisite plan, while **Install all** submits SDK operations first and drains them before dependent LSPs.
- SDK activation revalidates any installed dependent LSP against the newly active SDK (real toolchain probes + strict-sandbox LSP initialize/diagnostic probe); on failure the previous healthy SDK directory is restored and the dependent metadata is left untouched. Stale recorded SDK versions surface truthful `unhealthy`/repair state. Legacy LSP installations are preserved non-destructively and explicit host overrides remain opt-in.
- Managed SDK verification separates host-side trusted distribution inspection (version/sysroot identity) from runtime compile/link/test health probes. The runtime probes (gofmt, Go compile/link/run/test, Rust compile/link/run/test, in both `verifyGoSDK`/`verifyRustSDK` and broker managed LSP probes) execute through the shared isolated workload primitive with network denial, explicit read-only SDK/linker roots, a writable bounded probe directory, and resource/quota limits; if strict OS isolation is unavailable they fail closed with `ErrToolchainIsolationRequired` (no process-containment fallback). The opt-in `MAWAM_SDK_SMOKE=go|rust|all` real smoke (`TestManagedSDKRealInstallSmoke`) remains the owner-authorized path for a host that provides strict OS isolation (bwrap/Landlock with network isolation or Windows restricted sandbox).
- **Environment limitation / honest evidence:** the agent-owned Linux Firecracker sandbox used for Issue #102 does not permit `bwrap --proc`/network isolation and its Landlock driver lacks full network denial, so strict isolated real SDK smoke and real managed LSP diagnostics were **NOT RUN/passed** there; SDK/LSP pairing, component identity, tamper/symlink, isolation-denial, Windows linker resolution, and fake-toolchain staging/rollback regressions were exercised by focused tests. Earlier host-side/inspection-only downloads are not claimed as strict isolated smoke. Windows/macOS real SDK smoke and native Windows linker execution remain owner-authorized CI/manual evidence, not claimed by Linux tests.

## 2. High-Code Dependencies Cache, API & Limits

- **REST:** `GET /api/v1/projects/:project/dependencies`, `/dependencies/graph`, `/dependencies/explain`, `/dependencies/diff`, `/dependencies/audit-preview`, `POST /dependencies/audit-consents`, `POST /dependencies/audits` (`consentId` + `confirm=true`), `GET /dependencies/audits/:id`, `POST /dependencies/evidence`; `PUT /dependencies/overrides` is Low-Code only (`highcode_use_changeset` on High-Code).
- **MCP:** `project_dependency_graph`, `source_dependency_explain`, `source_dependency_audit`, `source_dependency_diff`, `source_dependency_evidence_submit`.
- **Cache/consent keys:** `consentSnapshotKey` binds project, `SnapshotID`, revision, `treeDigest`, sorted evidence IDs/digests/revisions, and root; `scopeDigest` adds sorted exact public coordinates. Audit reuse key adds `scopeResolved`, evidence identity, scope digest, and coordinate digest.
- **Bounds:** 64 roots · 16 MiB manifest · 20k nodes / 80k edges · 200 nodes / 800 edges per page · 200 list records/page · 50 preview coords/page · 100 exclusions shown · 4 MiB evidence · 100 OSV coords/batch · ≤500 advisory lookups · max 2 concurrent + 4 queued (`429 scan_queue_full`) · 30s timeout · consent 10m TTL (max 256) · audit 24h TTL · explain 10 paths / 20 hops.
- **Assurance:** graph inspection and OSV audits are informational, never SBOM or `TRUSTED_VERIFIED`. Submitted evidence is stamped `AGENT_REPORTED`.
- **Browser evidence:** [`../assets/issue-76/README.md`](../assets/issue-76/README.md) (final sidebar-only state + superseded historical pre-correction labels; JSON records local, pruned PNG binaries indexed at the pinned pre-redesign commit in [`historical-evidence-archive.md`](historical-evidence-archive.md)).

```sh
cd backend
go test ./internal/projectdeps -count=1
go test ./internal/sandboxd -run 'TestAuditNodeJS|TestBuildAudit|TestVerifyNodeJSUsesNextProductionBuildAndPreview' -count=1
go test ./internal/http -run 'TestOpenAPIAndScalarContract|TestIDEAndHighCodeHTTPRoutes' -count=1
cd ../apps
node node_modules/typescript/bin/tsc -b
node node_modules/eslint/bin/eslint.js src/features/ide src/domain/dependency-graph.ts src/store/dependency-store.ts src/adapters/dependencies-graph-api.ts --max-warnings 0
```

## 3. Desktop Native Smoke & Security Boundary Details

- **Packaging pins:** Wails `v3.2.0` (`-tags production,gtk3` on Linux), `linuxdeploy` `1-alpha-20251107-1`, `appimagetool` `1.9.1`, NSIS `3.10`, macOS `hdiutil`/`codesign`.
- **Runtime attach:** `mawam.instance.json` must be regular non-symlink, owner-only (`0600` Unix / restricted DACL Windows). Stores instance ID, random secret, PID + OS process-start identity, host/port, issuer, version/revision. Verifier checks PID liveness + start identity, sends fresh challenge to `/api/v1/runtime/identity` (no proxy/redirect), verifies HMAC-SHA256 proof.
- **Shutdown:** Authenticated `POST /api/v1/runtime/shutdown` with challenge-bound HMAC proof; forced kill only after timeout and fresh proof check. Desktop-initiated daemons carry `owner=desktop:<launch-token>:<desktop-pid>` and stop on window close; CLI-owned daemons stay running.
- **Single-instance lock:** `state/mawam.desktop.lock`. Linux uses Wails D-Bus session-bus lock; without a bus, second launch exits cleanly instead of opening a duplicate window.
- **Device pairing auth:** Unified RFC 8628 pairing for browser and desktop with a bounded server-side transaction store, stable sealed browser credential used as the ordering-independent transaction binding proof (one active pairing and one reserved start per browser, initialized before provider start; no mutable per-transaction binding cookie), and desktop `mawam_desktop_instance` generation binding. Desktop generation rotation shares the short `desktopAuthTxMu` critical section with final GitHub callback persistence (no provider I/O inside either lock). Sealed web sessions are bound to the stable browser credential and a bounded positive server-side live-session registry (missing/expired/evicted/revoked records fail closed; logout removes that browser credential positive records, and restart requires re-pairing; browser credential lifetime is refreshed to cover the full 8-hour session lifetime; API and SSE sealed-session read paths validate both); desktop starts without a companion cookie use one stable server-side provisional instance/generation per browser until completion emits the final rotated cookie. Provider network calls never run under the global finalization lock; each start/poll uses a cancellable transaction context, a closed manager cancels late starts, and status completion is two-phase/atomic under a short finalization lock. Status polling is demand-driven with server-enforced interval/slow_down/backoff (no shortening below provider minimums or Retry-After), single-use completion, and permanent desktop revocation tombstone. Desktop system-browser launch uses the vetted main-frame bridge; desktop logout returns `{"desktop":true}` and local logout never exposes or redirects to a provider `end_session_url`. Broker-mode GitHub handoff retains only the verified Nexus ID token as the existing broker bearer; default GitHub Device Flow retains no Nexus token.
- **Native WebView policy:** starts on inert scriptless `GET /api/v1/desktop/bootstrap` (`default-src 'none'`). Installs OS hooks (WebKitGTK `decide-policy`/`create`, macOS `WKNavigationDelegate`, WebView2 `NavigationStarting`/`NewWindowRequested` pinned adapter) before loading Studio. Bridge injected only on verified first-party main-frame origin; only token-bound `open-external:<http(s) URL>` is exposed. No Go services bound; `/wails/runtime.js` not served.
- **Smoke script (`scripts/desktop/native-smoke.mjs`):** verifies `/healthz`, real native window (X11/Win32/CoreGraphics), controlled close/daemon cleanup, device-pairing auth status/retired-route behavior, no automatic external browser launch before explicit sign-in, and security fixture (blocks external redirects, untrusted top nav, native popups, spoofed iframe bridge messages; confirms file-input/download-attribute surface). Actual OS file-picker/save-dialog interaction is not automated.

Historical Linux smoke PNG binary was pruned during the Issue #77 asset cleanup; its immutable link is indexed in [`historical-evidence-archive.md`](historical-evidence-archive.md). Smoke contract details remain documented above.

## 4. Trusted Verification Deferred Capability Ledger (Issue #60)

Current runtime: `execbroker.VerifyService` has optional `TrustedAttestationVerifier` (`verify_publish.go` / `verify_gates.go`). When `nil` (default), `trusted_evidence_boundary` fails closed (`status: "blocked"`, `provenance: "BLOCKED_UNVERIFIED"`). `DefaultCoverageThreshold = 0.0` (numerical coverage is diagnostic only).

| Prerequisite (deferred, not provisioned) | Required binary / DB | Current state |
| --- | --- | --- |
| CycloneDX 1.6 JSON Schema | Pinned schema validator | Structural invariants only (`sbom_schema_conformance` blocked) |
| Go vulnerability audit | `govulncheck` + offline `GOVULNDB` + `GOMODCACHE` | Not provisioned in offline sandbox |
| TypeScript verification | `tsc` + instrumented `vitest`/`c8` + offline advisory DB | Not provisioned |
| Rust verification | `cargo` + `cargo-llvm-cov`/`tarpaulin` + `cargo-audit` + RustSec | Not provisioned |
| Web / Fullstack E2E | Sandboxed headless Chromium / Playwright | Not provisioned |
| Media verification | Sandboxed media renderer / validator | Not provisioned |
| SQL engine execution | Live DB migration execution | Blocked by `AGENTS.md` §6 |

Planned (not deployed) attestation flow: read-only source snapshot + host-owned unwritable `GOCOVERDIR`/`NODE_V8_COVERAGE` → post-exit coverage + CycloneDX 1.6 digest + artifact SHA-256 → in-toto SLSA v1.2 statement (`https://in-toto.io/Statement/v1`) → DSSE envelope signed by host KMS/HSM → `TrustedAttestationVerifier.VerifyAttestation`.

### Deferred Ledger (NOT Implemented / NOT Passed)

- [ ] Independent trusted High-Code verification/instrumentation and artifact-bound attestation (positive + adversarial negative tests).
- [ ] Fresh runtime/toolchain advisory evidence and offline dependency mirrors across Go/Node/TS/Rust/browser/media.
- [ ] Positive verified High-Code publication across advertised stack matrix.
- [ ] External client/provider smoke evidence where still missing (mocks are not live verification).
- [ ] SQL execution remains restricted by `AGENTS.md` §6; no verifier daemon or KMS/HSM deployed.

## 5. Native Windows Sandbox Verification Evidence

Detailed design, threat model, roles, and commands live in [`../windows-native-sandbox.md`](../windows-native-sandbox.md).

- Driver: `windows-restricted` (`backend/internal/sandboxd/windows_sandbox_*.go`), minimum Windows 10 build 17763 AMD64.
- Setup: `mawam sandbox-setup` (same-account UAC elevation under an administrator account; creates standard `MawamSandbox{Offline,Local,Online}` accounts, managed local group, DPAPI credentials, SID-scoped firewall rules, persistent WFP loopback-block filters for offline/local accounts, protected marker, then verifies account logon, firewall policy, and WFP filters). The non-elevated parent passes its original user SID, bounds the elevated child wait to cover the child timeout, checks wait/exit-query errors, and re-verifies strict readiness under the original non-elevated identity before reporting success. Cross-account UAC credential elevation is rejected before any state mutation because user-scoped DPAPI credentials must belong to the original account. Desktop installs run the bundled CLI at `%LOCALAPPDATA%\Programs\Masih Awam Workspace\mawam.exe sandbox-setup` (or Start Menu → Masih Awam Workspace → Masih Awam Workspace CLI); no `PATH` entry is added, and Settings shows the exact command plus the no-restart Refresh/Recheck path.
- Loopback containment: Windows Firewall does not filter loopback, so setup installs persistent WFP `ALE_AUTH_CONNECT_V4/V6` block filters for offline/local roles conditioned on the role account SID, shared read capability SID, and loopback flag. Filter security descriptors grant administrators full control and authenticated users `FWPM_ACTRL_READ` only, allowing non-elevated `doctor`/readiness checks to verify filters via `FwpmFilterGetByKey0` without trusting the marker or requiring elevation. Readback validation checks persistent/not-disabled flags, provider/sublayer/layer, block action, both condition field/match/value semantics, loopback flag value, and the exact account and read-capability SIDs with `FWPM_ACTRL_MATCH_FILTER` ACE masks; malformed descriptors, extra ACEs/SIDs/conditions, and identity mismatches fail closed.
- Native validation: the manual CI workflow's Windows job provisions the sandbox, verifies `doctor --json` `strictReady=true`, runs native Windows sandbox unit and real isolation tests (filesystem, loopback/internet denial, process-tree cleanup, cross-workload denial, storage quota), provisions all managed stacks with real health probes in dependency order (SDKs before LSPs, LSP diagnostics, Remotion/Chromium/FFmpeg render, gopls build against the managed Go SDK), exercises managed Node build/test and sandboxed preview loopback connectivity, and runs the desktop installer smoke on an interactive session. The Windows desktop smoke invokes the installed package's bundled `mawam.exe sandbox-setup` by absolute path with `mawam` absent from `PATH`, verifies bundled `doctor --json` `strictReady=true` with `windows-restricted`, then launches the installed desktop application and uploads the real Windows screenshot artifact. Windows workload temp workspaces are canonicalized to long paths before Vite/Vitest runs because Vite rejects 8.3 short paths containing `~` (`RUNNER~1`; vitejs/vite#22892, #23062, PR #23066).
- macOS/Linux behavior and existing release asset contract are unchanged; Windows release smoke requires `doctor --json` `strictReady=true` after setup.
- Runner limitation: hosted validation executes on GitHub Actions `windows-latest` (Windows Server AMD64 interactive session); Windows 10/11 client desktop install remains supported by the same OS primitives and local Windows 10 build 19041 setup/isolation checks, but CI provisioning evidence is from the hosted Windows Server runner.
