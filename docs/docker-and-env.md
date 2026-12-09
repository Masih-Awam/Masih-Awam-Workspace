# Docker & Environment

## Container Topology

```mermaid
flowchart LR
  subgraph Standalone["compose.yaml (Default)"]
    CLI["mawam CLI (npm)"] --> App["app (:8787)"]
    App --> AppVol[("data volume (SQLite)")]
    App <-->|"app_sandbox (internal)"| Sandbox["sandbox (:9000)"]
    Sandbox -->|"sandbox_egress (HTTPS allowlist + SHA-256)"| Reg["nodejs.org / registry.npmjs.org"]
    Sandbox --> SbVol[("sandbox-state / toolchains")]
    Sandbox <-->|"sandbox_runner (internal)"| Runner["runner (:9001, UID/PID/netns isolated)"]
    Runner -->|"runner_publish (9100-9199)"| Preview["Isolated App Previews"]
  end
  subgraph Optional["compose.shared-dbs.yaml (Optional)"]
    Sandbox --> PG[("shared-postgres")]
    Sandbox --> MY[("shared-mysql")]
    Sandbox --> MA[("shared-mariadb")]
  end
```

> **Topology & Security Note (#14 / #13 / #12 / #21):** `sandbox` receives controlled HTTPS egress (`sandbox_egress`) with connection-time IP filtering and SHA-256 verification solely for toolchain provisioning. Untrusted build/test/preview workloads remain isolated in `runner` on `sandbox_runner` (`internal: true`) + `runner_publish` without access to `app_sandbox`, `sandbox_egress`, or Docker daemon sockets. Removing `runner` as a third service requires an owner-approved scoped container control plane rather than weakening workload isolation.

## CLI Lifecycle (`@masih-awam/workspace` / `mawam`)

Supported platforms: Linux / macOS (`x64`, `arm64`), Node.js `>= 20`, Docker Engine + Docker Compose v2.

```bash
mawam doctor                # Check Docker, Compose v2, Node.js, and Studio /healthz
mawam start [--with-nexus]  # Start stack preserving existing data volumes
mawam status                # Show container status and Studio readiness
mawam logs [service]        # Tail logs (app, sandbox, runner)
mawam stop                  # Stop containers without removing volumes
mawam update [--with-nexus]# Rebuild/pull and restart idempotently
```

## Common Commands

```bash
# Start standalone (app + sandbox)
docker compose up -d --build

# Start with optional shared dev databases
docker compose -f compose.shared-dbs.yaml up -d --wait
SHARED_NETWORK=<network> docker compose -f compose.yaml -f compose.shared.yaml up -d --no-build

# View logs / stop
docker compose logs -f app sandbox
docker compose down
```

## Environment Variables (`app` & `sandbox`)

| Variable | Default | Purpose |
| --- | --- | --- |
| `APP_BIND_HOST` | `127.0.0.1` | Host interface Compose binds for `app` (`8787`) and `runner` (`9100-9199`). Keep `127.0.0.1` behind a host reverse proxy; set explicitly to opt into external binding |
| `BIND_HOST` | `127.0.0.1` | Server listen address (`0.0.0.0` inside the Docker `app` container so host loopback port publishing works) |
| `PORT` | `8787` | Single HTTP port for SPA + API + OIDC + Runtime proxy |
| `ISSUER` | `http://localhost:8787` | Public origin & OIDC issuer URL (`https://` enables `Secure` cookies) |
| `DB_DRIVER` | `sqlite` | Primary app DB: `sqlite`, `postgres`, `mysql`, or `mariadb` |
| `DB_DSN` | `data/masihawam.db` | SQLite file path or driver DSN |
| `ADMIN_EMAIL` | `admin@masihawam.com` | First-boot admin email |
| `ADMIN_PASSWORD` | auto-generated | First-boot admin password (min 12 chars). If unset, a unique random password is generated and logged once on first boot |
| `ADMIN_PASSWORD_FILE` | none | Path to a file containing `ADMIN_PASSWORD` (e.g. Docker secret); wins over `ADMIN_PASSWORD` |
| `SANDBOX_URL` | `http://sandbox:9000` | Private URL of `sandboxd` |
| `PROJECT_DB_HOSTS` | none | Comma-separated DB hosts connectors may dial |
| `PROJECT_DB_DIR` | `/data/projects` | Allowed directory for SQLite project databases |

## Exposing Safely (Reverse Proxy + HTTPS)

`compose.yaml` binds ports to `127.0.0.1` by default so a fresh installation is never exposed directly to the public internet. Put an HTTPS-terminating reverse proxy in front and set `ISSUER` to the public `https://` URL:

```mermaid
flowchart LR
  Browser["Browser (HTTPS)"] --> Proxy["Reverse Proxy (:443, Caddy/Nginx)"]
  Proxy -->|"127.0.0.1:8787"| App["app (:8787)"]
```

- **Caddy**:
  ```caddyfile
  workspace.example.com {
    reverse_proxy 127.0.0.1:8787
  }
  ```
- **Environment (`.env`)**:
  - Set `ISSUER=https://workspace.example.com` (turns on `Secure` cookies and sets the OIDC issuer).
  - Pre-seed `ADMIN_PASSWORD_FILE` (or read the generated one-time password from `docker compose logs app`).
  - Only set `APP_BIND_HOST=0.0.0.0` if you intentionally want direct non-loopback access (for example behind a separate firewall or load balancer).
