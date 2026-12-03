# Docker & Environment

## Container Topology

```mermaid
flowchart LR
  subgraph Standalone["compose.yaml (Default)"]
    App["app (:8787)"] --> AppVol[("data volume (SQLite)")]
    App <--> Sandbox["sandbox (:9000)"]
    Sandbox --> SbVol[("sandbox_state volume")]
  end
  subgraph Optional["compose.shared-dbs.yaml (Optional)"]
    Sandbox --> PG[("shared-postgres")]
    Sandbox --> MY[("shared-mysql")]
    Sandbox --> MA[("shared-mariadb")]
  end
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
| `PORT` | `8787` | Single HTTP port for SPA + API + OIDC + Runtime proxy |
| `ISSUER` | `http://localhost:8787` | Public origin & OIDC issuer URL (`https://` enables `Secure` cookies) |
| `DB_DRIVER` | `sqlite` | Primary app DB: `sqlite`, `postgres`, `mysql`, or `mariadb` |
| `DB_DSN` | `data/masihawam.db` | SQLite file path or driver DSN |
| `ADMIN_EMAIL` | `admin@masihawam.com` | First-boot admin email |
| `ADMIN_PASSWORD` | `SecureMasihAwamPassword99!` | First-boot admin password (min 12 chars) |
| `SANDBOX_URL` | `http://sandbox:9000` | Private URL of `sandboxd` |
| `PROJECT_DB_HOSTS` | none | Comma-separated DB hosts connectors may dial |
| `PROJECT_DB_DIR` | `/data/projects` | Allowed directory for SQLite project databases |
