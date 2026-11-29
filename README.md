# Masih Awam Workspace

Agentic AI workspace: **prompt → low-code → code**. Think OutSystems, driven by AI agents.

> UI only for now. The Go Fiber backend comes after the UI is verified.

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
cd apps
npm ci
npm run dev
```

Log in with any valid email and a non-empty password (demo, no backend).

Landing page and docs: same steps in `web/`.

## Commands

| Command | Does |
| --- | --- |
| `npm run dev` | Dev server |
| `npm test` | Tests (`apps/` only) |
| `npm run lint` | ESLint, zero warnings |
| `npm run build` | Typecheck + build to `dist/` |
| `npm run preview` | Serve the build |

## Layout

```text
apps/   workspace product
  src/domain/     pure logic, no React
  src/features/   screens and editors
  src/store/      Zustand stores
  test/           tests
web/    landing page and docs
```

## Telemetry

Editor **Run** always fills the Debugger. To also export OpenTelemetry:

- Set `VITE_OTEL_EXPORTER_OTLP_ENDPOINT` in `apps/.env.local`, e.g. `http://localhost:4318`.
- Use the base URL. `/v1/logs` and `/v1/traces` are added.
- Never captured: headers, URLs, bodies, raw errors.
- A Log Message node sends what you put in it, so keep secrets out.

## Docker

For `web/` only. Port 8080, health check at `/healthz`.

```bash
cd web
docker build -t masih-awam-workspace .
docker run --rm -p 8080:8080 masih-awam-workspace
```

## Contributing

Rules for humans and agents: [AGENTS.md](AGENTS.md).
