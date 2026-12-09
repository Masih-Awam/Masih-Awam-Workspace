# Masih Awam Workspace

Agentic AI workspace: **prompt → low-code → production code**.

## Big Picture

```mermaid
flowchart LR
  DB["Database (Tables & Schema)"] -- "shared tables" --> BE["Backend (Express / NestJS)"]
  BE -- "exposed APIs & OpenAPI" --> FE["Frontend (React + Vite)"]
  FS["Full-stack (FE + BE)"] --- DB
  BE -- "1-Click Publish" --> SB["Sandbox (:9000)"]
  FE -- "1-Click Publish" --> SB
```

## Project Types

| Kind | Output | Purpose |
| --- | --- | --- |
| **Frontend** | React + Vite + Tailwind + Feature-based modules | Client SPA consuming Backend APIs & design tokens |
| **Backend** | Node.js (Express / NestJS) + OpenAPI 3.1.0 + Scalar `/docs` | REST APIs, flows, workflows, timers, DB access |
| **Full-stack** | Frontend + Backend in one project | End-to-end app |
| **Database** | Shared entity model + SQL migrations | Single source of truth for tables & rollbacks |

## Quick Start

### Option A — Docker (Recommended)

```bash
docker compose up -d --build
```

- Open `http://localhost:8787` (bound to `127.0.0.1` by default; see [docs/docker-and-env.md](docs/docker-and-env.md) for reverse-proxy HTTPS setup)
- Initial admin: `admin@masihawam.com` with a unique password generated on first boot (`docker compose logs app`), or pre-set via `ADMIN_PASSWORD_FILE` / `ADMIN_PASSWORD`

### Option B — Local Dev (Go 1.27+ & Node 26 LTS)

```bash
cd apps && npm ci && npm run build
cd ../backend && go run ./cmd/server
```

- UI live rebuild (no separate port; Go serves `apps/dist`): `cd apps && npm run dev`

## Commands

| Scope | Command | Purpose |
| --- | --- | --- |
| `apps/` | `npm run dev` | Rebuild `dist/` on save |
| `apps/` | `npm run lint` | ESLint (`--max-warnings 0`) |
| `apps/` | `npm run build` | Typecheck (`tsc -b`) + Vite build |
| `apps/` | `npm test` | Vitest suite (`apps/test/`) |
| `backend/` | `go test ./...` | Go unit & HTTP integration tests |
| `web/` | `npm run dev` | Marketing landing page |

## Repository Layout

```text
├── apps/          React + Vite Studio UI (`src/domain/`, `src/features/`, `src/store/`, `test/`)
├── backend/       Go + Fiber server (`internal/codegen/`, `internal/http/`, `internal/sandboxd/`)
├── docs/          Human guides (architecture, workflows, generated code layout, Docker)
├── web/           Marketing landing page
├── compose.yaml   Standalone `app` (:8787) + `sandbox` (:9000)
├── CONTRIBUTING.md Human & agent contribution workflow
└── AGENTS.md      Repository rules for AI agents
```

## Documentation

| Guide | Covers |
| --- | --- |
| [docs/architecture.md](docs/architecture.md) | System topology, auth flow, CSP & sandbox isolation |
| [docs/projects-and-workflow.md](docs/projects-and-workflow.md) | Prompt → Frontend / Backend / Full-stack → 1-Click Publish workflow |
| [docs/generated-code-layout.md](docs/generated-code-layout.md) | Feature-based output trees & infra standards |
| [docs/docker-and-env.md](docs/docker-and-env.md) | Containers, shared DB overlay & environment variables |
| [backend/README.md](backend/README.md) | Go server, OIDC PKCE & DB connector internals |
| [CONTRIBUTING.md](CONTRIBUTING.md) | Mandatory public issue -> branch -> PR workflow for humans & agents |
| [AGENTS.md](AGENTS.md) | Strict engineering rules for AI coding agents |

## Contributing

Every human contributor and AI coding agent MUST follow [CONTRIBUTING.md](CONTRIBUTING.md) and [AGENTS.md](AGENTS.md):

1. Verify the canonical upstream and your contribution fork/remote are `PUBLIC` via GitHub metadata.
2. Link or open a GitHub issue (general to details, diagram first) before changing code.
3. Work on a dedicated branch from `main` (never commit or push directly to `main`), pass all pre-push quality gates, and open a PR to `main`.

## License

Licensed under **GNU AGPL-3.0** (`AGPL-3.0-only`). See [LICENSE](LICENSE) and [NOTICE](NOTICE) for mandatory attribution and source disclosure requirements.
