# Masih Awam Workspace

Agentic AI workspace: **prompt → low-code → code**. Think OutSystems, driven by AI agents.

> Login is real now: a Go backend (OIDC + PKCE) that also serves the app on one port. See [backend/README.md](backend/README.md). The rest is still UI only.

## Big picture

Projects share things by reference:

```mermaid
flowchart LR
  DB[Database] -- tables --> BE[Backend / Full-stack]
  BE -- exposed services --> FE[Frontend / Full-stack]
  DS[Design System] -- tokens + UI Components --> FE
```

| Project | Holds |
| --- | --- |
| Frontend | Screens, Blocks, client logic |
| Backend | Server logic, Repository, exposed APIs |
| Full-stack | Frontend + Backend in one |
| Database | Shared tables |
| Design System | Tokens (colors, fonts, radius, widths) + UI Components |

## How a screen is built

```mermaid
flowchart LR
  DS[Design System] --> TB[Toolbox]
  TB -- drag --> S[Screen / Block]
  S --> C[Tailwind classes]
  M[Manual panel] <--> C
  C <--> K[Code view]
```

- Toolbox = the UI Components of the chosen Design System. None chosen → empty.
- A use of a component follows it, until it sets something itself.
- Manual and Code are one style, two views.

## Quick start

Node.js 22+.

```bash
cd apps && npm ci && npm run build
cd ../backend && go run ./cmd/server
```

Open <http://localhost:8787> and sign in as `admin@masihawam.com` (password in [backend/README.md](backend/README.md)). The app has no port of its own: Go serves it. While editing the UI, run `npm run dev` in `apps/` (it rebuilds `dist/` on every save, no server) and refresh.

Landing page and docs: `cd web && npm ci && npm run dev`.

## Commands

| Command | Does |
| --- | --- |
| `npm run dev` | Rebuild `dist/` on every save. No dev server: Go serves it |
| `npm test` | Tests (`apps/` only) |
| `npm run lint` | ESLint, zero warnings |
| `npm run build` | Typecheck + build to `dist/` |

## Layout

```text
apps/   workspace product
  src/domain/     pure logic, no React
  src/features/   screens and editors
  src/store/      Zustand stores
  test/           tests
backend/ Go: login, the sandbox and its database connectors, serves apps/dist
web/    landing page and docs
```

## Telemetry

Editor **Run** always fills the Debugger. To also export OpenTelemetry:

- Set `VITE_OTEL_EXPORTER_OTLP_ENDPOINT` in `apps/.env.local`, e.g. `http://localhost:4318`.
- Use the base URL. `/v1/logs` and `/v1/traces` are added.
- Never captured: headers, URLs, bodies, raw errors.
- A Log Message node sends what you put in it, so keep secrets out.

## Docker

Two containers: `app` (the API and the built app, on one port) and `sandbox` (the database connectors). Details in [backend/README.md](backend/README.md#docker).

`compose.yaml` runs completely standalone with zero DB container dependencies:

```bash
docker compose pull && docker compose up -d --no-build
```

Open <http://localhost:8787>. By default `app` uses SQLite on the `data` volume; set `DB_DRIVER` / `DB_DSN` (external primary DB) and `PROJECT_DB_HOSTS` (external project DBs) in `.env` when connecting to external databases.

For optional local shared dev databases (`shared-postgres`, `shared-mysql`, `shared-mariadb`; credentials in [backend/README.md](backend/README.md#local-shared-databases)), start `compose.shared-dbs.yaml` and attach the `compose.shared.yaml` overlay:

```bash
docker compose -f compose.shared-dbs.yaml up -d --wait
SHARED_NETWORK=<network name> docker compose -f compose.yaml -f compose.shared.yaml up -d --no-build
```

Nothing is installed in the sandbox by default: pick a database engine in a project and the form asks to install its connector first.

`web/` (landing page and docs) has its own Dockerfile: port 8080, health check at `/healthz`.

```bash
cd web
docker build -t masih-awam-workspace-web .
docker run --rm -p 8080:8080 masih-awam-workspace-web
```

## Contributing

Rules for humans and agents: [AGENTS.md](AGENTS.md).
