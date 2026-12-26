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

### Option 1 — Go Install

```bash
go install github.com/Masih-Awam/Masih-Awam-Workspace/backend/cmd/mawam@latest
mawam doctor
mawam start --open
```

### Option 2 — npm Wrapper (Installs Native Go Binary)

```bash
npm install -g @masih-awam/workspace
mawam doctor
mawam start --open
```

- **Release Checksum Trust Boundary**: `@masih-awam/workspace` verifies downloaded release binaries against its bundled `release-checksums.json` manifest shipped inside the npm package. Because the expected SHA-256 digests are pinned in the published package rather than fetched from the same remote download origin, a compromised or tampered download mirror cannot substitute a matching checksum file.

### Option 3 — Build From Source

```bash
npm ci --workspace=masih-awam-workspace-app
npm run build
./bin/mawam serve
```

## CLI Commands

| Command | Purpose |
| --- | --- |
| `mawam serve` | Run web UI, API, OIDC, MCP (`/mcp`), and OS sandbox in the foreground |
| `mawam mcp [--projects-dir DIR] [--task-id ID]` | Run the native Go MCP server over `stdio` for local CLI/IDE agents (pass `--task-id` or `MAWAM_TASK_ID` to scope mutating governance tasks without setting a user identity or owner-session privileges) |
| `mawam start [--open]` | Start background daemon and optionally open browser |
| `mawam stop` | Stop background daemon cleanly (`SIGTERM`, preserving all data) |
| `mawam restart` | Restart background daemon |
| `mawam status` | Show daemon PID, health, XDG paths, and local URL |
| `mawam logs [-f] [--tail N]` | Inspect or stream daemon logs |
| `mawam doctor [--json]` | Probe OS sandbox drivers (`bwrap`, Landlock ABI, `sandbox-exec`), paths, Node.js, and health |
| `mawam reset-admin-password` | Reset administrator password via hidden TTY prompt (`golang.org/x/term` cross-platform echo suppression with automatic terminal state restoration; aborts without plaintext fallback if echo suppression fails), `--password-file <path>` (`0600` on Unix), `--password-stdin`, `ADMIN_PASSWORD_FILE`, or `ADMIN_PASSWORD` (plaintext `--password` is retired; conflicting sources are rejected) |

## Platform Support & OS Sandboxing Drivers

- **CLI (`mawam`)**: supported on **Linux, macOS, and Windows**.
- **Native sandbox Node.js provisioning & OS isolation**: supported on **Linux and macOS**.

| Platform | Driver (`SANDBOX_DRIVER`) | Capabilities (`FS` / `PID` / `Net` / `RLimit`) | Mechanisms |
| --- | --- | --- | --- |
| Linux | `auto` (`bwrap` preferred) | `bwrap`: Yes / Yes / Yes / Yes; `landlock`: Yes / No / No / Yes | Unprivileged namespaces (`--unshare-pid/ipc/uts`, `--unshare-net` for builds/tests), Linux Landlock LSM, `PR_SET_NO_NEW_PRIVS`, `SYS_PRLIMIT64`, `Setpgid`, `Pdeathsig` |
| macOS | `seatbelt` | Yes / No / Yes / Yes | Apple `/usr/bin/sandbox-exec` profile (deny network for builds/tests, restrict filesystem writes to project workspace), `setrlimit`, `Setpgid` |
| Windows / `basic` | `basic` (`degradedMode: true`) | No / No / No / Basic | CLI commands and local server; OS-level sandboxing and native sandbox Node.js provisioning require Linux or macOS |

Set `WORKLOAD_REQUIRE_OS_SANDBOX` (defaults to `true`) to fail closed unless `bwrap`, Landlock, or `sandbox-exec` is active (and fail closed on `IsolateNet` workloads when `WORKLOAD_REQUIRE_OS_SANDBOX=true` if the active driver lacks `networkIsolation`). Set `WORKLOAD_ALLOW_UNSAFE_BASIC=true` only for explicit local development opt-in.

## XDG Directories & Environment Variables

By default, state lives under standard XDG directories (`~/.local/share/mawam`, `~/.local/state/mawam`, `~/.config/mawam`). Set `MAWAM_HOME` to isolate all state into a single directory.

| Variable | Default | Purpose |
| --- | --- | --- |
| `MAWAM_HOME` | unset (uses XDG) | Overrides data, state, config, projects, and sandbox directories under one root |
| `BIND_HOST` / `PORT` | `127.0.0.1` / `8787` | Listen address & single HTTP port |
| `ISSUER` | `http://localhost:8787` | Public origin & OIDC issuer (`https://` enables `Secure` cookies) |
| `WEB_DIR` | unset (uses embedded SPA) | Override built SPA directory on disk |
| `DB_DRIVER` / `DB_DSN` | `sqlite` / XDG SQLite DB | Primary store (`sqlite`, `postgres`, `mysql`, `mariadb`) |
| `ADMIN_EMAIL` / `ADMIN_PASSWORD*` | `admin@masihawam.com` / unset | **Default (unset)**: interactive first-run setup in the Web UI (enter email and create password). **Preconfigured**: set `ADMIN_EMAIL` and `ADMIN_PASSWORD_FILE` (or `ADMIN_PASSWORD`) before first start (`*_FILE` takes precedence in server startup; conflicting sources are rejected in `reset-admin-password`). |
| `SANDBOX_DRIVER` | `auto` | Force OS isolation driver (`auto`, `bwrap`, `landlock`, `seatbelt`, `basic`) |
| `WORKLOAD_REQUIRE_OS_SANDBOX` | `false` | Require kernel/namespace sandbox (`bwrap`, Landlock, or `sandbox-exec`) |
| `PROJECT_DB_HOSTS` / `PROJECT_DB_DIR` | unset / XDG project-dbs | Allowed project DB hosts and SQLite root |
| `MAWAM_TASK_ID` | unset | Explicit governance task ID for `mawam mcp` (`stdio`) mutations (overridden by `--task-id`); attaches only `TaskID` without fabricating a user identity or granting owner-session privileges |

## Exposing Behind a Reverse Proxy

```caddyfile
workspace.example.com {
  reverse_proxy 127.0.0.1:8787
}
```

Set `ISSUER=https://workspace.example.com` so OIDC metadata and `Secure` session cookies match your public origin.
