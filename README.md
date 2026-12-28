# Masih Awam Workspace

Agentic coding workspace with **two authoring modes** in one native Go runtime: **Low-Code** visual Studio projects and **High-Code** canonical source projects, driven from the Desktop window, CLI, browser SPA, or MCP agents.

> **AI coding agents — read [`AGENTS.md`](AGENTS.md) first.** It is the canonical rulebook (Workspace app vs Workspace projects, Go backend policy, focused verification, 800-line limit, security standards, and contribution workflow).

![Masih Awam Workspace product overview: Desktop, CLI, browser and MCP surfaces over one Go runtime with canonical project storage](docs/assets/overview.svg)

## What You Can Build

| Authoring mode | Canonical authority | Primary workflow |
| --- | --- | --- |
| **Low-Code** | Workspace project model (`model.yaml`, `layout.json`, `.revision.json`) | Visual Studio (`Data => Logic => Interface`) or MCP semantic tools; codegen to React/Vite, Node.js, or Next.js; explicit 1-Click Publish verification |
| **High-Code** | Immutable committed source revisions (`source/.revision.json`, `treeDigest`) | IDE explorer/editor/preview/LSP, or agent `source_checkout` → edit in agent compute → `source_checkpoint` / `source_apply_changeset`; explicit trusted verification |

Both modes share one Go backend, project catalog, OS sandbox, dependency provisioning, and authenticated realtime sync. Routine agent checks run in **agent-owned compute**, not the Workspace sandbox or owner infrastructure.

## Surfaces & Realtime Sync

| Surface | What it provides |
| --- | --- |
| **Desktop** (Wails v3.2.0) | Native window over the same loopback runtime; external links and SSO open in the system browser (RFC 8252) |
| **CLI** (`mawam`) | Headless server/daemon, stdio MCP, desktop launcher, doctor, logs, admin reset; pure-Go `CGO_ENABLED=0` binaries |
| **Web SPA** | Same-origin React Studio served from `:8787`; no second origin or port |
| **MCP** | Streamable HTTP (`/mcp`, Bearer token or session) and `mawam mcp` stdio; shared canonical domain engine |
| **Realtime sync** | Authenticated SSE invalidation streams + lightweight authoritative heads, cross-process committed-marker observer, and one shared frontend coordinator per project/catalog. Events carry metadata, never source contents or secrets; visible state converges from authoritative reads without page reload, while hidden panels stay lazy and drafts/conflicts are preserved. See [docs/realtime-sync.md](docs/realtime-sync.md). |

## Capabilities

| Capability | Summary |
| --- | --- |
| **Generated stacks** | Frontend React + Vite + Tailwind + shadcn/ui; Backend Node.js Express / Fastify / NestJS / Hapi + OpenAPI 3.1.0 + Scalar `/docs`; Full-stack Next.js App Router + TypeScript + Native SQL; Database PostgreSQL / MySQL / MariaDB / SQLite migrations. |
| **Design systems** | 7 presets (`shadcn`, `fluent`, `material`, `apple`, `linear`, `brutalist`, `avalonia`), semantic light/dark tokens, native `<video>`/`<svg>`/3D/GSAP media. |
| **Workspace provisioning** | Reviewed catalog for database connectors, Node.js toolchains, TS/Rust/Go language servers, and video renderer, with operations API, bounded logs, atomic activation, and recovery. See [docs/dependency-provisioning.md](docs/dependency-provisioning.md). |
| **High-Code dependencies** | Revision-bound dependency graph, explicit user-approved OSV consent, diff/explain, and `AGENT_REPORTED` remediation evidence; sidebar-only UI sharing Low-Code primitives. See [docs/high-code-dependencies.md](docs/high-code-dependencies.md). |
| **GitHub integration** | Per-user GitHub App Device Flow (default), direct App, or explicit broker OAuth; encrypted tokens; Low-Code bundle and High-Code source sync. See [docs/github-integration.md](docs/github-integration.md). |
| **Explicit publication/verification** | Low-Code 1-Click Publish / `project_verify_publish` runs validation (0 errors/warnings), codegen, build, lint, critical tests with meaningful assertions, security/browser gates; numerical coverage is diagnostic only. High-Code `source_verify` stays fail-closed on `trusted_evidence_boundary` until an external attestation verifier exists. Publishing is manual-only. |

## Quick Start

### Release Availability (validated 2026-12-29)

GitHub release `v0.1.0` is the latest published release and contains **three standalone CLI binaries plus `checksums.txt`**. Desktop packages are part of the planned six-asset AMD64 release contract but are **not published yet**; do not expect `mawam_linux_amd64.AppImage`, `mawam_windows_amd64_setup.exe`, or `mawam_darwin_amd64.dmg` downloads until a release includes them. Verify with `gh release view --repo Masih-Awam/Masih-Awam-Workspace --json assets`.

### Option A — Standalone CLI (available now)

Prerequisites: 64-bit Linux or Intel macOS for managed sandboxes (Windows CLI runs natively, but managed toolchains/sandboxing need WSL2 or a remote sandbox).

Use the canonical fail-closed recipe in [Verify a downloaded release asset](docs/cli-and-env.md#verify-a-downloaded-release-asset) before `chmod` or executing any binary. Set `VERSION=v0.1.0` and `ASSET=mawam_linux_amd64` on Linux (or `mawam_darwin_amd64` on Intel macOS; Windows uses the PowerShell equivalent for `mawam_windows_amd64.exe`). The recipe downloads the asset and `checksums.txt` from the same pinned release tag (avoiding `/latest/` redirect races), verifies **only the downloaded filename** against its single unambiguous manifest entry, fails closed on missing/duplicate/invalid/mismatched entries, and only then marks it executable and runs `doctor`/`start --open`. The checksum comparison detects corruption/truncation, not independent publisher authentication.

Verify exact asset names with `gh release view` and see [docs/cli-and-env.md](docs/cli-and-env.md#installation) for OS-specific notes, Go install (`go install github.com/Masih-Awam/Masih-Awam-Workspace/backend/cmd/mawam@latest`), and the staged npm wrapper.

**Desktop package (conditional)**: once a release includes desktop assets, install the matching `mawam_<os>_amd64` desktop package from that release page and launch it, or use `mawam desktop` with the installed `mawam-desktop`. Details and prerequisites are in [docs/desktop.md](docs/desktop.md).

### Option B — Build From Source

Prerequisites: Node.js 26 LTS and Go 1.27.5+ (matches `backend/go.mod`).

```bash
npm --prefix apps ci --workspaces=false
npm --prefix apps run build
node scripts/sync-webui.mjs
go -C backend build -o ../bin/mawam ./cmd/mawam
./bin/mawam doctor
./bin/mawam serve
```

For live development with the Go server serving `apps/dist` on port 3000: `npm run dev` (after installing app dependencies). Sign-in uses the configured Masih Awam Nexus OIDC SSO (`OIDC_ISSUER`); legacy local password login/setup routes are removed. `ADMIN_EMAIL` + `ADMIN_PASSWORD`/`ADMIN_PASSWORD_FILE` optionally seed an initial local provider admin. See [docs/cli-and-env.md](docs/cli-and-env.md#xdg-directories--environment-variables).

## Platform & Sandbox Support

| Platform | Desktop/CLI | OS sandbox | Managed toolchains & video |
| --- | --- | --- | --- |
| **Linux AMD64** | CLI available; desktop package in planned contract | `bwrap` or Linux Landlock + rlimits (fail-closed default) | Supported when required tools/prerequisites exist |
| **Intel macOS AMD64** | CLI available; desktop package in planned contract | `sandbox-exec` Seatbelt + rlimits | Supported when required tools/prerequisites exist |
| **Windows AMD64** | CLI available; desktop package in planned contract (WebView2 Evergreen required) | No native Windows project sandbox; use WSL2 or remote `SANDBOX_URL` | Unsupported natively; builtin connectors/CLI work |
| **ARM64 / Apple Silicon** | Not released or claimed | — | — |

Releases are unsigned; Windows SmartScreen and macOS Gatekeeper warn on first launch. See [docs/desktop.md](docs/desktop.md) and [docs/cli-and-env.md](docs/cli-and-env.md) for exact prerequisites, sandbox drivers, and lifecycle.

## Development, Publication & Release Lanes

| Lane | Trigger | Gate |
| --- | --- | --- |
| **Focused development** | Ordinary edits, commits, PRs to `dev` | Targeted tests/typecheck for the change; independent review; no automatic full suite, coverage, OSV, install, or build |
| **Explicit project publication/verification** | User explicitly requests publish/verify for a Workspace project | Validation 0 errors/warnings, codegen, build, lint, critical tests with meaningful assertions, security/browser/attestation gates as applicable; numerical coverage diagnostic only |
| **Owner-authorized repository CI & release** | Owner explicitly dispatches `.github/workflows/ci.yml` (`workflow_dispatch` only) | GitHub-hosted full checks + AMD64 asset build/smoke; publishes only after every check and six-asset verification passes on `main` |

```mermaid
flowchart LR
  F["Focused dev checks + independent review"] --> M["Merge dev -> main via protected PR"]
  M --> W{"Owner authorizes manual workflow_dispatch?"}
  W -- No --> S["Stop; release not published"]
  W -- "main dispatch" --> C["All CI checks + build/smoke six AMD64 assets"]
  C --> P{"All checks and assets pass?"}
  P -- No --> X["No tag or release"]
  P -- Yes --> R["Publish next patch release + checksums.txt"]
```

## Commands

### Build / run from source

| Scope | Command | Purpose |
| --- | --- | --- |
| Root | `npm run build` | Setup build: build SPA, sync embedded Web UI/skills (requires `apps/dist`), compile `./bin/mawam` |
| Root | `npm run dev` | Run Go `mawam serve` from source on port 3000 |
| Web | `npm --prefix web run dev` | Landing/docs marketing site |

### Focused development test examples (targeted checks only during edits)

| Scope | Command | Purpose |
| --- | --- | --- |
| Backend | `cd backend && go test ./internal/mcpserver -run 'TestMCPToolsAndResourcesEndToEnd' -count=1` | Targeted Go package + `-run` test example (not a full suite) |
| Apps | `cd apps && npm test -- test/domain/theme-presets.test.ts` | Targeted Vitest file example (not a full suite) |

### Explicit owner-requested full gates only (not mandatory pre-merge)

Run only when the owner explicitly requests full local verification (or inside the owner-authorized manual CI workflow). Bare `npm test` at the root, `npm --prefix apps test`, `npm --prefix web test`, and `npm --prefix cli test` run full suites.

| Scope | Command |
| --- | --- |
| `apps/` | `npm --prefix apps audit`, `npm --prefix apps run lint` (`--max-warnings 0`), `npm --prefix apps run build`, `npm --prefix apps test` (full Vitest suite) |
| `web/` if changed | `npm --prefix web audit`, `npm --prefix web run lint`, `npm --prefix web run build`, `npm --prefix web test` (full suite) |
| `cli/` | `npm --prefix cli test` (full CLI suite) |
| Root | `npm test` (full apps + CLI workspace suites) |
| `backend/` | `cd backend && gofmt -l .` (must be empty), `go vet ./...`, `golangci-lint run`, `govulncheck ./...`, `go test -race ./...` (full race suite) |

## Repository Layout

```text
├── apps/          React + Vite Studio SPA, IDE/Studio UI, domain, stores, shared sync coordinator, tests
├── backend/       Go single binary & unified runtime (cmd/mawam, internal/, cmd/mawam-desktop/, test/)
├── cli/           Thin npm binary shim + installer/release helper tests
├── web/           Marketing landing page and docs
├── docs/          Human guides + historical evidence under docs/assets/
├── scripts/       Build, sync, max-lines, release/desktop helpers
├── skills/        Canonical 24 bundled Agent Skills (mirrored to backend/internal/webui/skills/)
├── CONTRIBUTING.md Human contribution workflow (owner + external)
└── AGENTS.md      Canonical engineering rules for AI agents
```

## Documentation

| Guide | Covers |
| --- | --- |
| [docs/architecture.md](docs/architecture.md) | Runtime topology, authority/storage, auth, CSP/sandbox, realtime sync and compute boundaries |
| [docs/realtime-sync.md](docs/realtime-sync.md) | Event contract, cross-process observation, shared frontend coordinator, outcomes, recovery and measured evidence |
| [docs/mcp-architecture.md](docs/mcp-architecture.md) | MCP transports/auth, resources/tools inventory, parity matrix, Agent Skills and safety guarantees |
| [docs/projects-and-workflow.md](docs/projects-and-workflow.md) | Low-Code and High-Code workflows, generated stacks, design system and publication gates |
| [docs/generated-code-layout.md](docs/generated-code-layout.md) | Feature-based generated trees, Next.js full-stack layout, `ui-*` runtime and infra standards |
| [docs/high-code-dependencies.md](docs/high-code-dependencies.md) | Sidebar-only dependency graph, consent flow, OSV states, limits and remediation |
| [docs/dependency-provisioning.md](docs/dependency-provisioning.md) | Reviewed catalog, operations API, latest-activity UI, logs, recovery and platform boundaries |
| [docs/github-integration.md](docs/github-integration.md) | Per-user GitHub auth, Low-Code bundles, High-Code sync, grants, limits and recovery |
| [docs/cli-and-env.md](docs/cli-and-env.md) | CLI commands, install options, XDG paths, environment variables and sandbox drivers |
| [docs/desktop.md](docs/desktop.md) | Desktop packages, prerequisites, native smoke evidence, ownership/lifecycle, auth handoff and troubleshooting |
| [docs/ci-and-releases.md](docs/ci-and-releases.md) | Manual CI workflow, release jobs, versioning, publication safety, installer trust and branch protection |
| [docs/standards-traceability.md](docs/standards-traceability.md) | External standards, implementation controls, verification evidence and MCP auth gap |
| [docs/trusted-verification-provisioning.md](docs/trusted-verification-provisioning.md) | High-Code trusted-verification design, fail-closed boundary and deferred capability ledger |
| [backend/README.md](backend/README.md) | Go server internals, routes, auth/OIDC, connectors, config and checks |
| [CONTRIBUTING.md](CONTRIBUTING.md) | Contribution flow, roles, public preflight, review/handoff and manual CI summary |
| [AGENTS.md](AGENTS.md) | Canonical engineering, verification, security and documentation rules for AI agents |

## License

Licensed under **GNU AGPL-3.0** (`AGPL-3.0-only`). See [LICENSE](LICENSE) and [NOTICE](NOTICE) for mandatory attribution and source-disclosure requirements.
