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

The current workflow's release contract is **six AMD64 assets plus a real SHA-256 `checksums.txt`**: the three raw CLI executables (`mawam_linux_amd64`, `mawam_windows_amd64.exe`, `mawam_darwin_amd64`) and three desktop packages (`mawam_linux_amd64.AppImage`, `mawam_windows_amd64_setup.exe`, `mawam_darwin_amd64.dmg`). **Current availability (validated 2026-12-29):** the only published release, `v0.1.0`, contains the three CLI executables + `checksums.txt` and **no desktop packages**. New workflow releases require all six when produced.

#### Verify a downloaded release asset

Pin both downloads to the **same published release tag** (for example `VERSION=v0.1.0`; do not mix `/latest/` asset URLs with a separately resolved manifest). Select the single asset for your platform; the release `checksums.txt` covers every asset, so verify only the file you downloaded against its one unambiguous entry. Do not download other platforms merely to run a whole-manifest `-c` check on a partial download set.

| Platform | `ASSET` | Verification tool |
| --- | --- | --- |
| Linux AMD64 | `mawam_linux_amd64` | `sha256sum` (POSIX recipe below) |
| Intel macOS AMD64 | `mawam_darwin_amd64` | `shasum -a 256` (same POSIX recipe) |
| Windows AMD64 | `mawam_windows_amd64.exe` (or a desktop package when published) | PowerShell `Get-FileHash` recipe below |

The POSIX recipe fails closed if the entry is missing, duplicated/invalid, or mismatched, and keeps verification before `chmod`/execution. Set `ASSET=mawam_linux_amd64` on Linux or `ASSET=mawam_darwin_amd64` on Intel macOS:

```bash
set -eu
VERSION=v0.1.0
ASSET=mawam_linux_amd64
BASE="https://github.com/Masih-Awam/Masih-Awam-Workspace/releases/download/$VERSION"
curl -fL -o "$ASSET" "$BASE/$ASSET"
curl -fL -o checksums.txt "$BASE/checksums.txt"

verify_asset() {
  asset="$1"
  expected="$(awk -v f="$asset" '{ n=$2; sub(/^\*/, "", n); sub(/\r$/, "", n); if (n == f) print tolower($1) }' checksums.txt)"
  [ "$(printf '%s\n' "$expected" | grep -c . || true)" -eq 1 ] || {
    echo "checksums.txt must contain exactly one entry for $asset" >&2
    return 1
  }
  printf '%s\n' "$expected" | grep -Eq '^[0-9a-f]{64}$' || {
    echo "invalid sha256 entry for $asset" >&2
    return 1
  }
  if command -v sha256sum >/dev/null 2>&1; then
    actual="$(sha256sum "$asset" | awk '{print $1}')"
  else
    actual="$(shasum -a 256 "$asset" | awk '{print $1}')"
  fi
  [ "$actual" = "$expected" ] || {
    echo "sha256 mismatch for $asset" >&2
    return 1
  }
}

verify_asset "$ASSET"
chmod +x "$ASSET"
./"$ASSET" doctor
./"$ASSET" start --open
```

Windows AMD64 PowerShell equivalent (`$ErrorActionPreference = "Stop"` aborts on missing/mismatch before execution):

```powershell
$ErrorActionPreference = "Stop"
$Version = "v0.1.0"
$Asset = "mawam_windows_amd64.exe"
$Base = "https://github.com/Masih-Awam/Masih-Awam-Workspace/releases/download/$Version"
Invoke-WebRequest -Uri "$Base/$Asset" -OutFile $Asset
Invoke-WebRequest -Uri "$Base/checksums.txt" -OutFile checksums.txt
$entries = @(Get-Content checksums.txt | ForEach-Object {
  $parts = $_ -split "\s+", 2
  if ($parts.Count -eq 2 -and (($parts[1] -replace '^\*', '').Trim()) -eq $Asset) { $parts[0].ToLowerInvariant() }
})
if ($entries.Count -ne 1 -or $entries[0] -notmatch '^[0-9a-f]{64}$') {
  throw "checksums.txt must contain exactly one valid sha256 entry for $Asset"
}
$actual = (Get-FileHash -Algorithm SHA256 -Path $Asset).Hash.ToLowerInvariant()
if ($actual -ne $entries[0]) { throw "sha256 mismatch for $Asset" }
& ".\$Asset" version
```

Comparing against a checksum manifest fetched from the same release origin detects corruption/truncation, **not independent publisher authentication**. For an independent trust boundary, use the staged npm wrapper's bundled metadata or another trusted channel you already control.

Use the recipe with the appropriate `ASSET` for the current published release (`v0.1.0` has CLI assets only), or for a future release that includes desktop packages (verify availability first with `gh release view --repo Masih-Awam/Masih-Awam-Workspace --json assets`).

- **Windows:** when published, `mawam_windows_amd64_setup.exe` installs the per-user native desktop app (requires WebView2 Evergreen Runtime; installer detects and offers remediation); the raw `mawam_windows_amd64.exe` CLI is verified with the PowerShell recipe above. The bundled CLI is at `%LOCALAPPDATA%\Programs\Masih Awam Workspace\mawam.exe`; PATH is not silently modified. The CLI/GUI run natively, but Windows is **not** a native Workspace project sandbox — native sandbox Node.js provisioning and OS-level isolation require Linux or macOS (WSL2 recommended; GUI launch does not require WSL2).
- **macOS:** when published, `mawam_darwin_amd64.dmg` installs `Masih Awam Workspace.app` (Intel macOS 12+ only; unsigned — right-click Open). The raw CLI `mawam_darwin_amd64` is verified with the POSIX recipe (`ASSET=mawam_darwin_amd64`; falls back to `shasum -a 256`). Bundled app CLI: `"/Applications/Masih Awam Workspace.app/Contents/MacOS/mawam"`.
- **Linux:** when published, `mawam_linux_amd64.AppImage` is executable with desktop entry/icon and bundles GTK3/WebKitGTK 4.1 plus the CLI (`./mawam_linux_amd64.AppImage cli ...`; verify its asset name with the same recipe before running). If FUSE is unavailable use `APPIMAGE_EXTRACT_AND_RUN=1` or `--appimage-extract`; baseline is x86-64 glibc Linux with GTK3/WebKitGTK 4.1, not every distro.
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

Prerequisites: Node.js 26 LTS and Go 1.27.5+ (`backend/go.mod`). The SPA and web packages carry their own lockfiles (`apps/package-lock.json`, `web/package-lock.json`).

```bash
npm --prefix apps ci --workspaces=false
npm --prefix apps run build
node scripts/sync-webui.mjs
go -C backend build -o ../bin/mawam ./cmd/mawam
./bin/mawam doctor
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

- **Prebuilt CLI/desktop releases**: Linux, macOS (Intel `darwin/amd64`), and Windows on **AMD64 (x64)** only. No ARM64 release assets are built or claimed. Current `v0.1.0` is CLI-only; desktop packages follow the planned six-asset contract.
- **Desktop runtime prerequisites**: Linux AppImage GTK3/WebKitGTK 4.1 (FUSE or extract fallback); Windows WebView2 Evergreen Runtime (per-user installer, unsigned); Intel macOS 12+ (unsigned DMG, Apple Silicon out of scope). Wails v3.2.0 Linux build uses GTK3/WebKitGTK 4.1, not GTK4/WebKitGTK 6.0.
- **Native sandbox Node.js provisioning & OS isolation**: supported on **Linux and macOS**. Windows CLI/desktop is not a native Windows project sandbox; use WSL2 for sandbox workloads (launching the GUI does not require WSL2).
- `mawam version` prints the injected release version and exact source commit (`mawam <version> (commit <sha>)`); development builds report `dev`.
- **Sign-in**: open `http://localhost:8787` and continue with the configured Nexus OIDC SSO (`OIDC_ISSUER`, PKCE S256, `HttpOnly` sealed session cookie; no tokens in JS). The built-in OIDC provider endpoints (`/oidc/*`) remain for configured `OIDC_CLIENTS`; local password login/setup routes are removed.

| Platform | Driver (`SANDBOX_DRIVER`) | Capabilities (`FS` / `PID` / `Net` / `RLimit`) | Mechanisms |
| --- | --- | --- | --- |
| Linux | `auto` (`bwrap` preferred) | `bwrap`: Yes / Yes / Yes / Yes; `landlock`: Yes / No / No / Yes | Unprivileged namespaces (`--unshare-pid/ipc/uts`, `--unshare-net` for builds/tests), Linux Landlock LSM, `PR_SET_NO_NEW_PRIVS`, `SYS_PRLIMIT64`, `Setpgid`, `Pdeathsig` |
| macOS | `seatbelt` | Yes / No / Yes / Yes | Apple `/usr/bin/sandbox-exec` profile (deny network for builds/tests, restrict filesystem writes to project workspace), `setrlimit`, `Setpgid` |
| Windows / `basic` | `basic` (`degradedMode: true`) | No / No / No / Basic | CLI commands and local server; OS-level sandboxing and native sandbox Node.js provisioning require Linux or macOS |

Set `WORKLOAD_REQUIRE_OS_SANDBOX` (defaults to `true`) to fail closed unless `bwrap`, Landlock, or `sandbox-exec` is active (and fail closed on `IsolateNet` workloads when `WORKLOAD_REQUIRE_OS_SANDBOX=true` if the active driver lacks `networkIsolation`). Set `WORKLOAD_ALLOW_UNSAFE_BASIC=true` only for explicit local development opt-in.

## Workspace Dependency Management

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

Desktop is a thin Wails v3.2.0 shell over the same loopback runtime; [desktop.md](desktop.md) is the detailed reference (auth handoff, native policy, smoke evidence, troubleshooting). Key invariants:

| Area | Behavior |
| --- | --- |
| **Shared state** | Desktop and CLI share XDG/`MAWAM_HOME` paths, projects, credentials, migrations, logs, and one loopback origin (`mawam.instance.json`, `mawam.lock`) |
| **Verified attach** | Owner-only metadata + PID/process-start identity + fresh HMAC challenge-response at `/api/v1/runtime/identity`; redirects/proxies disabled; foreign listeners never killed |
| **Ownership & stop** | Authenticated graceful `POST /api/v1/runtime/shutdown` first; window close stops only a desktop-owned daemon; CLI-owned runtime stays running; `mawam stop` stops explicitly |
| **External auth** | System-browser SSO/GitHub handoff (RFC 8252) with single-use instance/generation-bound transactions; no tokens in URL/JS/storage/bridge; no provider `end_session_url` returned to desktop JS |
| **Single window** | Per-profile `mawam.desktop.lock`; second launch focuses via Wails support where available or exits clearly |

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
| `ADMIN_EMAIL` / `ADMIN_PASSWORD*` | `admin@masihawam.com` / unset | Optional local admin seed: when `ADMIN_PASSWORD` or `ADMIN_PASSWORD_FILE` is set before first start, an initial local user row is created (`*_FILE` takes precedence; no random bootstrap password is auto-generated). Workspace browser sign-in itself uses Nexus OIDC SSO; legacy local password setup/login routes are removed. `mawam reset-admin-password` updates the configured account when it exists (conflicting password sources are rejected). |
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

Set `ISSUER=https://workspace.example.com` so OIDC metadata and `Secure` session cookies match your public origin. Reverse proxies must not buffer SSE for `/api/v1/projects/*/events` and `/api/v1/catalog/events` (the server emits `X-Accel-Buffering: no` and `Cache-Control: no-cache, no-transform`; ensure proxy buffering/compression does not delay frames).
