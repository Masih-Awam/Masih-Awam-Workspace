# Masih Awam Workspace

Agentic AI workspace: **prompt → low-code → production code**.

> [!IMPORTANT]
> **AI Coding Agents — Read [`AGENTS.md`](AGENTS.md) First.**
> Before modifying any file, installing packages, or running builds/tests, you **MUST** read and follow every rule in [`AGENTS.md`](AGENTS.md) (including the `Workspace app` vs `Workspace projects` disambiguation gate, the mandatory **Go backend** & toolchain policy — never replace/wrap Go with Node.js/Express — test placement & 100% coverage targets, 800-line file limit, OWASP/RFC 9457/OpenAPI 3.1.0 standards, and the public contribution workflow).

## Big Picture

```mermaid
flowchart LR
  DB["Database (Tables & Schema)"] -- "shared tables" --> BE["Backend (Express / NestJS)"]
  BE -- "exposed APIs & OpenAPI" --> FE["Frontend (React + Vite)"]
  FS["Full-stack (FE + BE)"] --- DB
  BE -- "1-Click Publish" --> SB["OS Sandbox (bwrap / Landlock / Seatbelt)"]
  FE -- "1-Click Publish" --> SB
```

## Key Capabilities

- **Dual-Surface Studio & Native MCP Server**: Visual drag-and-drop Studio (`apps/`) and an embedded Go MCP server (`mawam mcp` via `stdio` & `POST/GET /mcp` via Streamable HTTP + OAuth 2.1) sharing one canonical engine (`backend/internal/studio/`) with OCC + SSE live sync.
- **OutSystems-Grade Scoping & TrueChange Parity**: Strict `Data => Logic => Interface` layering, Screen/Block `locals` vs persistent `clientVariable`s, owned Screen/Block Actions (`ownerId`) with tracked `inputs`/`outputs`/`locals`, and 100% TS ↔ Go validation parity (`project_validate`).
- **6 Design System Presets & Rich Media**: `shadcn`, `fluent`, `material`, `apple`, `linear`, `brutalist`, per-screen `colorMode` (`light`/`dark`), native `<video>` & `<svg>` primitives, Three.js/GSAP `motionScript`, and design-system-agnostic `ui-*.tsx` runtime codegen.
- **Visual Reference & Preview QA**: Built-in Pure-Go CDP screenshot & DOM inspection (`web_reference_inspect`, `web_reference_screenshot`, `ui_preview_screenshot`) for 1:1 visual verification.
- **1-Click Publish Quality Gates**: Enforces 0 TrueChange errors/warnings, Biome + TypeScript checks, AAA Vitest unit tests with **>90% measured target/node/branch/assertion coverage**, 0 npm vulnerabilities, and an IDE-grade resizable code viewer in Studio.

## Project Types

| Kind | Output | Purpose |
| --- | --- | --- |
| **Frontend** | React + Vite + Tailwind + Feature-based modules | Client SPA consuming Backend APIs & design tokens |
| **Backend** | Node.js (Express / NestJS) + OpenAPI 3.1.0 + Scalar `/docs` | REST APIs, flows, workflows, timers, DB access |
| **Full-stack** | Frontend + Backend in one project | End-to-end app |
| **Database** | Shared entity model + SQL migrations | Single source of truth for tables & rollbacks |

## Quick Start (Zero Docker, Single Go Binary)

### Option A — Native CLI via npm or Go

```bash
# Install via npm (installs native Go binary)
npm install -g @masih-awam/workspace

# Or install directly with Go (1.27+)
go install github.com/Masih-Awam/Masih-Awam-Workspace/backend/cmd/mawam@latest

mawam doctor
mawam start --open
```

- Default URL: `http://localhost:8787` (bound to `127.0.0.1` by default; see [docs/cli-and-env.md](docs/cli-and-env.md))
- Initial admin: `admin@masihawam.com` with a unique password written once to `~/.local/state/mawam/admin-bootstrap-password` (or `$MAWAM_HOME`)

### Option B — Build & Run From Source

```bash
npm ci --workspace=masih-awam-workspace-app
npm run build
./bin/mawam serve
```

- Development mode (live Go server serving `apps/dist` on port 3000): `npm run dev`

## Commands

| Scope | Command | Purpose |
| --- | --- | --- |
| Root | `npm run build` | Build SPA, sync embedded web UI, compile `./bin/mawam` |
| Root | `npm run dev` | Run Go `mawam serve` directly from source |
| `apps/` | `npm run lint` | ESLint (`--max-warnings 0`) |
| `apps/` | `npm test` | Vitest suite (`apps/test/`) |
| `cli/` | `npm test` | Native CLI launcher tests (`cli/test/`) |
| `backend/` | `go vet ./... && golangci-lint run && go test -race ./...` | Go static checks, linter & race tests |
| `web/` | `npm run dev` | Marketing landing page |

## Repository Layout

```text
├── apps/          React + Vite Studio UI (`src/domain/`, `src/features/`, `src/store/`, `test/`)
├── backend/       Go + Fiber server & unified CLI (`cmd/mawam/`, `internal/codegen/`, `internal/http/`, `internal/sandboxd/`)
├── cli/           Thin npm binary shim (`@masih-awam/workspace`) resolving native `mawam`
├── docs/          Human guides (architecture, CLI & OS sandboxing, workflows, generated code layout)
├── web/           Marketing landing page
├── CONTRIBUTING.md Human & agent contribution workflow
└── AGENTS.md      Repository rules for AI agents
```

## Documentation

| Guide | Covers |
| --- | --- |
| [docs/architecture.md](docs/architecture.md) | System topology, auth flow, CSP & OS sandbox isolation |
| [docs/mcp-architecture.md](docs/mcp-architecture.md) | Go MCP server (`stdio` + Streamable HTTP), Studio parity, SSE live sync & Agent Skills |
| [docs/projects-and-workflow.md](docs/projects-and-workflow.md) | Prompt → Frontend / Backend / Full-stack → 1-Click Publish workflow |
| [docs/generated-code-layout.md](docs/generated-code-layout.md) | Feature-based output trees, agnostic `ui-*` runtime & infra standards |
| [docs/cli-and-env.md](docs/cli-and-env.md) | `mawam` CLI, XDG paths, OS sandbox drivers (`bwrap`/`landlock`/`seatbelt`) & env vars |
| [backend/README.md](backend/README.md) | Go server, OIDC PKCE, OS sandbox internals & DB connectors |
| [CONTRIBUTING.md](CONTRIBUTING.md) | Mandatory public issue -> branch -> PR workflow for humans & agents |
| [AGENTS.md](AGENTS.md) | Strict engineering rules for AI coding agents |

## License

Licensed under **GNU AGPL-3.0** (`AGPL-3.0-only`). See [LICENSE](LICENSE) and [NOTICE](NOTICE) for mandatory attribution and source disclosure requirements.
