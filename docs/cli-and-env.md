# CLI & Environment

## Native Architecture (Single Binary, Zero Docker)

```mermaid
flowchart LR
  CLI["mawam CLI (Go binary)"] --> HTTP["Web UI (go:embed SPA) + API + OIDC (:8787)"]
  CLI --> AppDB[("SQLite WAL / Postgres / MySQL")]
  CLI --> Sandbox["In-Process Sandbox Engine"]
  Sandbox -->|"Multicall _connector"| Conn["SQLite / Postgres / MySQL / MariaDB Drivers"]
  Sandbox -->|"Linux: bwrap / Landlock / prlimit\nmacOS: sandbox-exec / rlimit"| Runtimes["Isolated Builds, Tests & Previews"]
```

## Installation

### Option 1 — Prebuilt Native CLI & Desktop Release (AMD64)

Releases publish exactly six AMD64 assets plus a real SHA-256 manifest: the three raw CLI executables (`mawam_linux_amd64`, `mawam_windows_amd64.exe`, `mawam_darwin_amd64`) and three desktop packages (`mawam_linux_amd64.AppImage`, `mawam_windows_amd64_setup.exe`, `mawam_darwin_amd64.dmg`), plus `checksums.txt`. Historical `v0.1.0` contained only the three CLI assets; new releases require all six.

```bash
# Latest stable release — standalone CLI (headless, CGO_ENABLED=0)
curl -fL -O https://github.com/Masih-Awam/Masih-Awam-Workspace/releases/latest/download/mawam_linux_amd64
curl -fL -O https://github.com/Masih-Awam/Masih-Awam-Workspace/releases/latest/download/checksums.txt
sha256sum -c checksums.txt
chmod +x mawam_linux_amd64
./mawam_linux_amd64 doctor
./mawam_linux_amd64 start --open

# Native desktop package (available in releases that include desktop assets)
curl -fL -O https://github.com/Masih-Awam/Masih-Awam-Workspace/releases/latest/download/mawam_linux_amd64.AppImage
chmod +x mawam_linux_amd64.AppImage
./mawam_linux_amd64.AppImage
./mawam_linux_amd64.AppImage cli version

# Exact version (example v0.1.1)
curl -fL -O https://github.com/Masih-Awam/Masih-Awam-Workspace/releases/download/v0.1.1/mawam_linux_amd64
curl -fL -O https://github.com/Masih-Awam/Masih-Awam-Workspace/releases/download/v0.1.1/checksums.txt
```

- **Windows:** run `mawam_windows_amd64_setup.exe` for the per-user native desktop app (requires WebView2 Evergreen Runtime; installer detects and offers remediation), or run the raw `mawam_windows_amd64.exe` CLI (verify with `Get-FileHash -Algorithm SHA256`). The bundled CLI is at `%LOCALAPPDATA%\Programs\Masih Awam Workspace\mawam.exe`; PATH is not silently modified. The CLI/GUI run natively, but Windows is **not** a native Workspace project sandbox — native sandbox Node.js provisioning and OS-level isolation require Linux or macOS (WSL2 recommended; GUI launch does not require WSL2).
- **macOS:** open `mawam_darwin_amd64.dmg` and copy `Masih Awam Workspace.app` to Applications (Intel macOS 12+ only; unsigned — right-click Open). Bundled CLI: `"/Applications/Masih Awam Workspace.app/Contents/MacOS/mawam"`. Raw CLI remains `mawam_darwin_amd64`.
- **Linux:** `mawam_linux_amd64.AppImage` is executable with desktop entry/icon and bundles GTK3/WebKitGTK 4.1 plus the CLI (`./mawam_linux_amd64.AppImage cli ...`). If FUSE is unavailable use `APPIMAGE_EXTRACT_AND_RUN=1` or `--appimage-extract`; baseline is x86-64 glibc Linux with GTK3/WebKitGTK 4.1, not every distro.
- **No ARM64 release claims:** ARM64 builds/emulation, signing/notarization, extra DEB/RPM/MSI packages, auto-update, and npm registry publication are out of scope.
- See [docs/desktop.md](desktop.md) for desktop lifecycle/ownership, external-browser auth handoff, security boundaries, install/update/uninstall and troubleshooting.

### Option 2 — Go Install

```bash
go install github.com/Masih-Awam/Masih-Awam-Workspace/backend/cmd/mawam@latest
mawam doctor
mawam start --open
```

### Option 3 — npm Wrapper (Staged Package with Trusted Bundled Checksums)

The wrapper resolves native binaries only for Linux, macOS, and Windows **AMD64 (x64)** and derives `CLI_VERSION` from `cli/package.json`. npm registry publication is **not** automated and requires separate owner authorization.

- **Release Checksum Trust Boundary**: `@masih-awam/workspace` verifies downloaded release binaries against its bundled `release-checksums.json` manifest shipped inside the npm package. Because the expected SHA-256 digests are pinned in the published package rather than fetched from the same remote download origin, a compromised or tampered download mirror cannot substitute a matching checksum file.
- Repository `cli/release-checksums.json` ships empty (`{}`) — no placeholder or ARM64 digests. A package distributed outside this repository must be staged with the release version and **actual** SHA-256 digests for the three AMD64 assets and installed/verified before distribution; placeholder digests are always rejected.
- If no trusted manifest entry exists for the version, the installer safely fails unless it can build from source with Go or `MAWAM_BIN` points to a usable binary.

### Option 4 — Build From Source

```bash
npm ci --workspace=masih-awam-workspace-app
npm run build
./bin/mawam serve
```

## CLI Commands

| Command | Purpose |
| --- | --- |
| `mawam serve` | Run web UI, API, OIDC, MCP (`/mcp`), and OS sandbox in the foreground |
| `mawam desktop [serve flags]` | Launch/focus the installed native Wails desktop entry point (never silently falls back to a browser; fails clearly if desktop components are missing) |
| `mawam mcp [--projects-dir DIR] [--task-id ID]` | Run the native Go MCP server over `stdio` for local CLI/IDE agents (pass `--task-id` or `MAWAM_TASK_ID` to scope mutating governance tasks without setting a user identity or owner-session privileges) |
| `mawam start [--open]` | Start the shared background daemon and optionally open browser |
| `mawam stop` | Stop background daemon cleanly (`SIGTERM`, preserving all data) |
| `mawam restart` | Restart background daemon |
| `mawam status` | Show daemon PID, health, XDG paths, and local URL |
| `mawam logs [-f] [--tail N]` | Inspect or stream daemon logs |
| `mawam doctor [--json]` | Probe OS sandbox drivers (`bwrap`, Landlock ABI, `sandbox-exec`), paths, Node.js, and health |
| `mawam reset-admin-password` | Reset administrator password via hidden TTY prompt (`golang.org/x/term` cross-platform echo suppression with automatic terminal state restoration; aborts without plaintext fallback if echo suppression fails), `--password-file <path>` (`0600` on Unix), `--password-stdin`, `ADMIN_PASSWORD_FILE`, or `ADMIN_PASSWORD` (plaintext `--password` is retired; conflicting sources are rejected) |

## Platform Support & OS Sandboxing Drivers

- **Prebuilt CLI/desktop releases**: Linux, macOS (Intel `darwin/amd64`), and Windows on **AMD64 (x64)** only. No ARM64 release assets are built or claimed.
- **Desktop runtime prerequisites**: Linux AppImage GTK3/WebKitGTK 4.1 (FUSE or extract fallback); Windows WebView2 Evergreen Runtime (per-user installer, unsigned); Intel macOS 12+ (unsigned DMG, Apple Silicon out of scope). Wails v3.2.0 Linux build uses GTK3/WebKitGTK 4.1, not GTK4/WebKitGTK 6.0.
- **Native sandbox Node.js provisioning & OS isolation**: supported on **Linux and macOS**. Windows CLI/desktop is not a native Windows project sandbox; use WSL2 for sandbox workloads (launching the GUI does not require WSL2).
- `mawam version` prints the injected release version and exact source commit (`mawam <version> (commit <sha>)`); development builds report `dev`.

| Platform | Driver (`SANDBOX_DRIVER`) | Capabilities (`FS` / `PID` / `Net` / `RLimit`) | Mechanisms |
| --- | --- | --- | --- |
| Linux | `auto` (`bwrap` preferred) | `bwrap`: Yes / Yes / Yes / Yes; `landlock`: Yes / No / No / Yes | Unprivileged namespaces (`--unshare-pid/ipc/uts`, `--unshare-net` for builds/tests), Linux Landlock LSM, `PR_SET_NO_NEW_PRIVS`, `SYS_PRLIMIT64`, `Setpgid`, `Pdeathsig` |
| macOS | `seatbelt` | Yes / No / Yes / Yes | Apple `/usr/bin/sandbox-exec` profile (deny network for builds/tests, restrict filesystem writes to project workspace), `setrlimit`, `Setpgid` |
| Windows / `basic` | `basic` (`degradedMode: true`) | No / No / No / Basic | CLI commands and local server; OS-level sandboxing and native sandbox Node.js provisioning require Linux or macOS |

Set `WORKLOAD_REQUIRE_OS_SANDBOX` (defaults to `true`) to fail closed unless `bwrap`, Landlock, or `sandbox-exec` is active (and fail closed on `IsolateNet` workloads when `WORKLOAD_REQUIRE_OS_SANDBOX=true` if the active driver lacks `networkIsolation`). Set `WORKLOAD_ALLOW_UNSAFE_BASIC=true` only for explicit local development opt-in.

## Workspace Dependency Management (`#74`)

All Workspace-managed connector, toolchain, language-server and video dependency installation lives in **Workspace Settings** (Databases / Toolchains & LSP). It is backed by one Go operation lifecycle and persisted under `<XDG state>/sandbox/dependency-operations.json`.

```mermaid
flowchart LR
  UI["Workspace Settings / API"] --> OPS["/api/v1/dependencies/operations"]
  OPS --> SBX["Go sandboxd: catalog, staging, checksum, health, atomic activation"]
  SBX --> ITEMS["Connectors + Node.js + Rust Analyzer + TS LSP + gopls + Video"]
```

- Operations use authenticated session routes, same-origin JSON CSRF guard, and RFC 9457 typed Problem Details; legacy connector/toolchain endpoints remain compatible through the same service.
- Operation history, logs and retries are private to the signed-in actor (`actorId`) while dependency inventory is shared; remote sandbox requests forward the actor scope internally and account switch/logout clears cached Operations/Settings state.
- Logs/events are bounded (`64 KiB` per operation, last 20 terminal operations, 7 days), sanitized/redacted and visible without a terminal; `mawam logs -f` remains the daemon log stream.
- Graceful workspace/daemon shutdown cancels active operations and contained subprocess groups, marks queued/active operations `interrupted` with retryable durable state, and reconciles interrupted rollbacks safely on restart.
- Toolchain/LSP/video provisioning runs under strict OS isolation by default (offline verification/build and LSP health probes are network-isolated; no degraded fallback unless explicitly opted out). Go prerequisite resolution uses explicit `MAWAM_GO_BIN`/reviewed GOROOT paths, validates binary/GOROOT permissions and SHA-256 identity, and never trusts arbitrary `PATH`.
- Provisioning is supported on Linux AMD64 and Intel macOS AMD64 with strict OS isolation/prerequisites. Native Windows managed toolchains remain unsupported (builtin native connectors and CLI still work; use WSL2 or a configured remote sandbox).
- Manual CI dispatch (`ci.yml`) includes reviewed upstream provenance checks (Node signed checksums, Rust published digests, Chrome trust evidence, gopls module/checksum/advisory checks, npm lock audits), native packaged connector/SQLite smoke on every OS, and real all-five provisioning smoke on Linux/macOS AMD64 (including Linux apt/dpkg sysroot verification).
- See [docs/dependency-provisioning.md](dependency-provisioning.md) for exact pins/provenance, platform boundaries, operation API, security controls, recovery and troubleshooting.

## Desktop Lifecycle & Ownership

- Desktop and CLI share XDG/`MAWAM_HOME` state and one loopback origin (default `http://localhost:8787` on `127.0.0.1`). No second server/port is started.
- Running runtimes write owner-only `state/mawam.instance.json` (owner, PID + OS process-start identity, profile, version/revision, exact listener host/port, issuer and random metadata secret). Metadata symlinks/insecure permissions or Windows owner/DACL problems are rejected. The runtime exposes a fresh-challenge `GET /api/v1/runtime/identity` HMAC proof and an authenticated `POST /api/v1/runtime/shutdown`; the secret is never transmitted to the candidate listener, and redirects/proxies are disabled. Desktop also requires loopback-only bind/issuer matching the exact port. Desktop/CLI starts, stops, cleanup and foreground `serve` startup serialize on `state/mawam.lock`; stale metadata/PID reuse is detected by OS process identity, unverified/legacy PID-only targets are never signalled, foreign port occupants are never killed, and incompatible revisions fail with guidance.
- Desktop starts the shared backend via `mawam serve` only when no verified loopback runtime exists. Authenticated graceful shutdown is attempted first (including on Windows), with forced termination only after re-verifying process and runtime identity. Window close stops a daemon owned by that desktop launch; a CLI-owned daemon is left running. Use `mawam stop` for an explicit stop and `mawam status` to inspect ownership/verification/version.
- `mawam desktop` resolves `mawam-desktop` beside the CLI or on PATH (`MAWAM_DESKTOP_BIN` override). Desktop double launches are focused via the Wails single-instance facility where available; a per-profile `state/mawam.desktop.lock` guarantees a second window is never created when that facility is unavailable, exiting with clear guidance instead.
- Auth uses the system browser (RFC 8252) with a short-lived single-use server-side transaction bound to the desktop instance/generation and OIDC transaction; successful completion yields a fresh HttpOnly Workspace session cookie only to the WebView. Desktop logout cancels pending Nexus/GitHub handoffs, rotates/clears the instance cookie, and returns no provider `end_session_url`/token hint to desktop JavaScript. Tokens are never passed through URL/query, JS, storage, clipboard or native bridge. Full details and security limitations are in [docs/desktop.md](desktop.md).

## XDG Directories & Environment Variables

By default, state lives under standard XDG directories (`~/.local/share/mawam`, `~/.local/state/mawam`, `~/.config/mawam`). Set `MAWAM_HOME` to isolate all state into a single directory.

| Variable | Default | Purpose |
| --- | --- | --- |
| `MAWAM_HOME` | unset (uses XDG) | Overrides data, state, config, projects, and sandbox directories under one root |
| `BIND_HOST` / `PORT` | `127.0.0.1` / `8787` | Listen address & single HTTP port |
| `ISSUER` | `http://localhost:8787` | Local Workspace public origin & local OIDC/MCP provider issuer (`https://` enables `Secure` cookies). Do not point this at Nexus. |
| `OIDC_ISSUER` / `NEXUS_OIDC_ISSUER` | `https://masihawam.com/oidc` | Upstream Masih Awam Nexus OIDC issuer for Workspace sign-in (PKCE `S256`, public client `workspace`, no client secret required). `OIDC_ISSUER` takes precedence over `NEXUS_OIDC_ISSUER`; set explicitly (e.g. `http://localhost:8790/oidc`) for local Nexus dev. |
| `OIDC_CLIENT_ID` / `NEXUS_OIDC_CLIENT_ID` | `workspace` | Upstream OIDC relying-party client ID (`OIDC_CLIENT_ID` takes precedence) |
| `OIDC_REDIRECT_URI` / `NEXUS_OIDC_REDIRECT_URI` | `<ISSUER>/api/v1/auth/callback` | Upstream OIDC callback URI (`OIDC_REDIRECT_URI` takes precedence). Hosted non-localhost callback URIs require explicit registration with the upstream OIDC provider. |
| `WEB_DIR` | unset (uses embedded SPA) | Override built SPA directory on disk |
| `MAWAM_DESKTOP_BIN` | unset (sibling/PATH lookup) | Explicit path to the installed `mawam-desktop` executable for `mawam desktop` (must be a usable file; missing/invalid fails clearly) |
| `DB_DRIVER` / `DB_DSN` | `sqlite` / XDG SQLite DB | Primary store (`sqlite`, `postgres`, `mysql`, `mariadb`) |
| `ADMIN_EMAIL` / `ADMIN_PASSWORD*` | `admin@masihawam.com` / unset | **Default (unset)**: interactive first-run setup in the Web UI (enter email and create password). **Preconfigured**: set `ADMIN_EMAIL` and `ADMIN_PASSWORD_FILE` (or `ADMIN_PASSWORD`) before first start (`*_FILE` takes precedence in server startup; conflicting sources are rejected in `reset-admin-password`). |
| `SANDBOX_DRIVER` | `auto` | Force OS isolation driver (`auto`, `bwrap`, `landlock`, `seatbelt`, `basic`) |
| `WORKLOAD_REQUIRE_OS_SANDBOX` | `true` | Require kernel/namespace sandbox (`bwrap`, Landlock, or `sandbox-exec`); set `false` only for explicit relaxed development mode |
| `MAWAM_GO_BIN` / `MAWAM_GO_BIN_SHA256` | unset | Optional explicit verified Go compiler path (absolute GOROOT `bin/go`) and optional 64-char SHA-256 pin for gopls provisioning |
| `PROJECT_DB_HOSTS` / `PROJECT_DB_DIR` | unset / XDG project-dbs | Allowed project DB hosts and SQLite root |
| `MAWAM_TASK_ID` | unset | Explicit governance task ID for `mawam mcp` (`stdio`) mutations (overridden by `--task-id`); attaches only `TaskID` without fabricating a user identity or granting owner-session privileges |

## Exposing Behind a Reverse Proxy

```caddyfile
workspace.example.com {
  reverse_proxy 127.0.0.1:8787
}
```

Set `ISSUER=https://workspace.example.com` so OIDC metadata and `Secure` session cookies match your public origin.
