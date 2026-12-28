# Masih Awam Workspace

Agentic AI workspace: **prompt → low-code → production code**.

> [!IMPORTANT]
> **AI Coding Agents — Read [`AGENTS.md`](AGENTS.md) First.**
> Before modifying any file, installing packages, or running builds/tests, you **MUST** read and follow every rule in [`AGENTS.md`](AGENTS.md) (including the `Workspace app` vs `Workspace projects` disambiguation gate, the mandatory **Go backend** & toolchain policy — never replace/wrap Go with Node.js/Express — risk-based test placement with no mandatory percentage coverage gate, 800-line file limit, OWASP/RFC 9457/OpenAPI 3.1.0 standards, and the public contribution workflow).

## Big Picture

```mermaid
flowchart LR
  Agent["Prompt / MCP + Skills"] --> Model["Studio Model (Data => Logic => Interface)"]
  Human["Visual Studio UI"] --> Model
  Model --> Gate["Generated Project 1-Click Publish Gate (0 warn · >90% cov · 0 vuln)"]
  Gate --> Runtime["OS Sandbox (bwrap / Landlock / Seatbelt)"]
  DB["Database (Tables & Schema)"] -- "shared tables" --> Runtime
```

## Key Capabilities

| Capability | Summary |
| --- | --- |
| **Desktop, CLI & Web** | Native Wails v3.2.0 desktop window (Windows/Linux/Intel macOS AMD64), standalone headless CLI/MCP, and browser mode share one loopback Go runtime and embedded Studio SPA. |
| **Dual-Surface Studio & MCP** | Visual Studio + native Go MCP (`stdio` / `/mcp`) with OCC & SSE live sync. |
| **Reactive Scoping & TrueChange** | Strict `Data => Logic => Interface` layering and TS ↔ Go validation parity. |
| **Design Systems & Media** | 6 presets (`shadcn`, `fluent`, `material`, `apple`, `linear`, `brutalist`), `<video>`, 3D/GSAP, agnostic `ui-*` runtime. |
| **Visual Reference & QA** | Pure-Go CDP DOM inspection and `fullPage` screenshot verification. |
| **1-Click Publish Gate** | Generated-project publish gate (Workspace projects): 0 errors/warnings, Biome + TS checks, >90% test coverage, 0 vulnerabilities. |

## Project Types

| Kind | Output | Purpose |
| --- | --- | --- |
| **Frontend** | React + Vite + Tailwind + Feature-based modules | Client SPA consuming Backend APIs & design tokens |
| **Backend** | Node.js (Express / NestJS) + OpenAPI 3.1.0 + Scalar `/docs` | REST APIs, flows, workflows, timers, DB access |
| **Full-stack** | Frontend + Backend in one project | End-to-end app |
| **Database** | Shared entity model + SQL migrations | Single source of truth for tables & rollbacks |

## Quick Start (Zero Docker, Single Go Binary)

### Option A — Native Desktop, Standalone CLI or Go Install (AMD64 Releases)

One product with three entry points over the same Go runtime and embedded Studio SPA:

| OS (AMD64/x64) | Desktop package | Standalone headless CLI |
| --- | --- | --- |
| Windows | `mawam_windows_amd64_setup.exe` (per-user installer, WebView2 Evergreen Runtime required) | `mawam_windows_amd64.exe` |
| Linux | `mawam_linux_amd64.AppImage` (GTK3/WebKitGTK 4.1 baseline; FUSE or extract fallback) | `mawam_linux_amd64` |
| Intel macOS | `mawam_darwin_amd64.dmg` containing `Masih Awam Workspace.app` | `mawam_darwin_amd64` |

All six assets plus real SHA-256 `checksums.txt` ship in the same release. The previous `v0.1.0` release contains only the three CLI assets; desktop links stay honestly unavailable on the landing page until a release that contains them exists.

```bash
# Standalone Linux CLI (headless, CGO_ENABLED=0, no GTK/WebKit needed)
curl -fL -O https://github.com/Masih-Awam/Masih-Awam-Workspace/releases/latest/download/mawam_linux_amd64
curl -fL -O https://github.com/Masih-Awam/Masih-Awam-Workspace/releases/latest/download/checksums.txt
sha256sum -c checksums.txt
chmod +x mawam_linux_amd64
./mawam_linux_amd64 doctor
./mawam_linux_amd64 start --open

# Native desktop package (latest release that includes desktop assets)
curl -fL -O https://github.com/Masih-Awam/Masih-Awam-Workspace/releases/latest/download/mawam_linux_amd64.AppImage
chmod +x mawam_linux_amd64.AppImage
./mawam_linux_amd64.AppImage          # desktop window (CLI: ./mawam_linux_amd64.AppImage cli version)

# Or install CLI directly with Go (1.27+)
go install github.com/Masih-Awam/Masih-Awam-Workspace/backend/cmd/mawam@latest
```

- Default origin: `http://localhost:8787` bound to `127.0.0.1`; desktop attaches only to a verified compatible loopback runtime for the same profile (`mawam.instance.json` owner/ACL/process-identity checks plus a fresh HMAC challenge-response, never sending the metadata secret over HTTP), or starts the bundled shared daemon. `mawam desktop` launches/focuses the installed native window and fails clearly when desktop components are missing.
- External links and Nexus/GitHub sign-in open in the system browser (RFC 8252) and complete through the trusted loopback origin; browser and WebView cookies are never copied. See [docs/desktop.md](docs/desktop.md).
- First-run admin setup:
  - **Default (interactive)**: when neither `ADMIN_PASSWORD` nor `ADMIN_PASSWORD_FILE` is set, open the Web UI to enter your administrator email and create a password.
  - **Preconfigured (headless/automated)**: set `ADMIN_EMAIL` and `ADMIN_PASSWORD_FILE` (or `ADMIN_PASSWORD`) before first start to seed the administrator account automatically.
- Platform support: releases publish native AMD64 (x64) packages and executables for **Linux, Intel macOS, and Windows**. Native sandbox Node.js provisioning and OS-level sandboxing (`bwrap` / Landlock / `sandbox-exec`) are supported on **Linux and macOS**; Windows runs the desktop/CLI natively but is not a native Windows project sandbox (WSL2 recommended) and launching the GUI does not require WSL2. ARM64 is not released. Windows/macOS packages are unsigned (expect OS warnings). The npm wrapper is only usable from a staged package carrying real bundled SHA-256 metadata; npm registry publication is not automated.
- Exact version downloads: replace `/latest/download/` with `/download/v0.1.1/` (see [docs/ci-and-releases.md](docs/ci-and-releases.md)).

### Option B — Build & Run From Source

```bash
npm ci --workspace=masih-awam-workspace-app
npm run build
./bin/mawam serve
```

- Development mode (live Go server serving `apps/dist` on port 3000): `npm run dev`

## Manual CI & Patch Releases

```mermaid
flowchart LR
  F["Focused tests + independent review"] --> M["Merge dev -> main (no mandatory CI)"]
  M --> O["Owner-authorized workflow_dispatch"]
  O --> C["All actual CI checks (frontend/backend/security/DB/E2E)"]
  C --> D{"ref = main?"}
  D -- "dev (optional validation)" --> V["Build/verify AMD64 assets only; no publish"]
  D -- "main" --> G{"All checks and assets pass?"}
  G -- No --> X["No tag or release"]
  G -- Yes --> R["Next patch tag v0.1.x + 6 AMD64 assets (desktop + CLI) + checksums.txt -> latest release"]
```

- One manual workflow ([`.github/workflows/ci.yml`](.github/workflows/ci.yml), `workflow_dispatch` only) owns every actual check and native release; pushes/PRs/merges/tags/schedules never trigger CI. `Frontend Fast Check` and `Backend Fast Check` are preserved as CI job names only; there are no required branch status checks, no commit-status reporter, and no `statuses: write` permission.
- Merge to `main` requires focused development verification and an independent `REVIEWER — APPROVED` for the exact head SHA, without mandatory pre-merge CI or duplicate full local suites.
- Agents must not dispatch or rerun CI unless the owner explicitly requests that run. Owner-authorized commands: `gh workflow run ci.yml --repo Masih-Awam/Masih-Awam-Workspace --ref dev` (optional validation only, never publishes) and `gh workflow run ci.yml --repo Masih-Awam/Masih-Awam-Workspace --ref main` (all checks + automatic patch release only if every check/build/asset passes).
- First release is `v0.1.0`; subsequent successful fresh `main` dispatches increment patch from the highest valid stable tag, while whole-workflow reruns resolve their original run marker version and verify the immutable release without moving latest backward. Artifact retries overwrite safely; publication rechecks `main` before PATCH and reconciles public failure state. Published releases are marked latest (`/releases/latest/download/`). Failed checks/builds never create or advance a version. See [docs/ci-and-releases.md](docs/ci-and-releases.md).

## Commands

| Scope | Command | Purpose |
| --- | --- | --- |
| Root | `npm run build` | Build SPA, sync embedded web UI, compile `./bin/mawam` |
| Root | `npm run dev` | Run Go `mawam serve` directly from source |
| `apps/` | `npm run lint` | ESLint (`--max-warnings 0`) |
| `apps/` | `npm test` | Vitest suite (`apps/test/`) |
| `cli/` | `npm test` | Native CLI launcher + release helper tests (`cli/test/`) |
| `backend/` | `go vet ./... && golangci-lint run && go test -race ./...` | Go final gates (only on explicit owner request) |
| `web/` | `npm run dev` | Marketing landing page |

## Repository Layout

```text
├── apps/          React + Vite Studio UI (`src/domain/`, `src/features/`, `src/store/`, `test/`)
├── backend/       Go + Fiber server & unified CLI (`cmd/mawam/`, `internal/codegen/`, `internal/http/`, `internal/sandboxd/`)
├── cli/           Thin npm binary shim (`@masih-awam/workspace`) resolving native `mawam`
├── scripts/       Build/sync/max-lines helpers and release versioning/publish tooling
├── docs/          Human guides (architecture, CLI, CI & releases, workflows, generated code layout)
├── web/           Marketing landing page
├── CONTRIBUTING.md Human & agent contribution workflow
└── AGENTS.md      Repository rules for AI agents
```

## Documentation

| Guide | Covers |
| --- | --- |
| [docs/architecture.md](docs/architecture.md) | System topology, auth flow, CSP & OS sandbox isolation |
| [docs/mcp-architecture.md](docs/mcp-architecture.md) | Go MCP server (`stdio` + Streamable HTTP), Studio parity, SSE live sync & Agent Skills |
| [docs/high-code-dependencies.md](docs/high-code-dependencies.md) | High-Code dependency graph, explicit OSV audit consent, revision diff & agent-owned remediation evidence |
| [docs/projects-and-workflow.md](docs/projects-and-workflow.md) | Prompt → Frontend / Backend / Full-stack → 1-Click Publish workflow |
| [docs/generated-code-layout.md](docs/generated-code-layout.md) | Feature-based output trees, agnostic `ui-*` runtime & infra standards |
| [docs/cli-and-env.md](docs/cli-and-env.md) | `mawam` CLI/downloads, `mawam desktop`, XDG paths, OS sandbox drivers & env vars |
| [docs/desktop.md](docs/desktop.md) | Native desktop/CLI/web distribution, lifecycle, auth handoff, security, install/update/uninstall & troubleshooting |
| [docs/ci-and-releases.md](docs/ci-and-releases.md) | Manual CI workflow, six-asset AMD64 desktop/CLI releases, patch versioning, checksums, retry/latest behavior |
| [backend/README.md](backend/README.md) | Go server, OIDC PKCE, OS sandbox internals & DB connectors |
| [CONTRIBUTING.md](CONTRIBUTING.md) | Mandatory public issue -> branch -> PR workflow for humans & agents |
| [AGENTS.md](AGENTS.md) | Strict engineering rules for AI coding agents |

## License

Licensed under **GNU AGPL-3.0** (`AGPL-3.0-only`). See [LICENSE](LICENSE) and [NOTICE](NOTICE) for mandatory attribution and source disclosure requirements.


## Dependency Provisioning

Workspace Settings centralizes database connector, toolchain, language server and video provisioning with pinned reviewed manifests, real operation progress/logs and transactional activation. See [docs/dependency-provisioning.md](docs/dependency-provisioning.md) and [docs/cli-and-env.md](docs/cli-and-env.md).
