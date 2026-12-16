# CLI & Environment

## Native Architecture (Single Binary, Zero Docker)

```mermaid
flowchart LR
  CLI["mawam CLI (Go binary)"] --> HTTP["Web UI (go:embed SPA) + API + OIDC (:8787)"]
  CLI --> AppDB[("SQLite WAL / Postgres / MySQL")]
  CLI --> Sandbox["In-Process Sandbox Engine"]
  Sandbox -->|"Multicall _connector"| Conn["SQLite / Postgres / MySQL / MariaDB Drivers"]
  Sandbox -->|"Linux: bwrap / Landlock / prlimit\nmacOS: sandbox-exec / rlimit"| Runtimes["Isolated Builds, Tests & Previews"]
  CLI -.->|"Optional OIDC PKCE + SSE"| Nexus["Masih Awam Nexus"]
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

### Option 3 — Build From Source

```bash
npm ci --workspace=masih-awam-workspace-app
npm run build
./bin/mawam serve
```

## CLI Commands

| Command | Purpose |
| --- | --- |
| `mawam serve` | Run web UI, API, OIDC, and OS sandbox in the foreground |
| `mawam start [--open]` | Start background daemon and optionally open browser |
| `mawam stop` | Stop background daemon cleanly (`SIGTERM`, preserving all data) |
| `mawam restart` | Restart background daemon |
| `mawam status` | Show daemon PID, health, XDG paths, and local URL |
| `mawam logs [-f] [--tail N]` | Inspect or stream daemon logs |
| `mawam doctor [--json]` | Probe OS sandbox drivers (`bwrap`, Landlock ABI, `sandbox-exec`), paths, Node.js, and health |
| `mawam reset-admin-password` | Reset administrator password via `--password`, `ADMIN_PASSWORD`, or `ADMIN_PASSWORD_FILE` |

## OS Sandboxing Drivers

| Platform | Driver (`SANDBOX_DRIVER`) | Mechanisms |
| --- | --- | --- |
| Linux | `auto` (prefers `bwrap`, falls back to `landlock` -> `basic`) | Unprivileged namespaces (`--unshare-pid/ipc/uts`, `--unshare-net` for builds/tests), Linux Landlock LSM (`V5` paths + `V4` network), `PR_SET_NO_NEW_PRIVS`, `SYS_PRLIMIT64`, `Setpgid`, `Pdeathsig` |
| macOS | `seatbelt` | Apple `/usr/bin/sandbox-exec` profile (deny network for builds/tests, restrict filesystem writes to project workspace), `setrlimit`, `Setpgid` |

Set `WORKLOAD_REQUIRE_OS_SANDBOX=true` to fail closed unless `bwrap`, Landlock, or `sandbox-exec` is active.

## XDG Directories & Environment Variables

By default, state lives under standard XDG directories (`~/.local/share/mawam`, `~/.local/state/mawam`, `~/.config/mawam`). Set `MAWAM_HOME` to isolate all state into a single directory.

| Variable | Default | Purpose |
| --- | --- | --- |
| `MAWAM_HOME` | unset (uses XDG) | Overrides data, state, config, projects, and sandbox directories under one root |
| `BIND_HOST` / `PORT` | `127.0.0.1` / `8787` | Listen address & single HTTP port |
| `ISSUER` | `http://localhost:8787` | Public origin & OIDC issuer (`https://` enables `Secure` cookies) |
| `WEB_DIR` | unset (uses embedded SPA) | Override built SPA directory on disk |
| `DB_DRIVER` / `DB_DSN` | `sqlite` / XDG SQLite DB | Primary store (`sqlite`, `postgres`, `mysql`, `mariadb`) |
| `ADMIN_EMAIL` / `ADMIN_PASSWORD*` | `admin@masihawam.com` / auto | First-boot admin (`*_FILE` overrides env var; random bootstrap password written `0600`) |
| `SANDBOX_DRIVER` | `auto` | Force OS isolation driver (`auto`, `bwrap`, `landlock`, `seatbelt`, `basic`) |
| `WORKLOAD_REQUIRE_OS_SANDBOX` | `false` | Require kernel/namespace sandbox (`bwrap`, Landlock, or `sandbox-exec`) |
| `PROJECT_DB_HOSTS` / `PROJECT_DB_DIR` | unset / XDG project-dbs | Allowed project DB hosts and SQLite root |
| `NEXUS_URL` / `NEXUS_TOKEN_KEY*` | unset / auto | Optional Cloud Nexus URL & `0600` AES-256-GCM sealing key |

## Exposing Behind a Reverse Proxy

```caddyfile
workspace.example.com {
  reverse_proxy 127.0.0.1:8787
}
```

Set `ISSUER=https://workspace.example.com` so OIDC metadata and `Secure` session cookies match your public origin.
