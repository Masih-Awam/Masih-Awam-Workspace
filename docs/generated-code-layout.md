# Generated Code Layout

Every Studio model compiles into idiomatic, feature-based source code for your chosen stack. New **High-Code** starter repositories use a language-native modular monorepo with feature boundaries, a concise root `AGENTS.md`, and a `README.md` layout diagram even when starting with one application; imported and existing repositories keep their own structure and instructions.

## High-Code Starter Repositories

| Profile family | Generated structure |
| --- | --- |
| Node.js / TypeScript | Root private `package.json` workspace + root `package-lock.json`, member under `apps/*` or `packages/*`, `src/app.mjs`/`app` composition root, `src/features/<feature>/` feature modules |
| React / Vite, Next.js | Root npm workspace; `apps/web/` member; feature components under `src/features/<feature>/`; Next.js `src/app/*` route entries stay thin |
| Go | Module with `cmd/<app>/main.go` entrypoint, `internal/app` composition, `internal/features/<feature>/` (or `features/<feature>/` for libraries); `go.work` only for validated multi-module coordination |
| Rust | Root Cargo workspace with real member crate(s) under `apps/*`, thin `main.rs`, `src/features/` modules; root `Cargo.lock` after authorized restore |
| Full-stack | Independent `apps/web` and `apps/api` components with native workspace/module discovery, root `openapi.json` contract, and root `Makefile` orchestration; `apps/web` declares `"test":"node --test"` with a real focused test (`apps/web/test/items-model.test.mjs`) and `allowJs` so `make test-web` / `npm --prefix apps/web test` passes offline without hidden `--if-present` |
| CLI / worker | Root npm workspace with thin `bin/` or `src/index.mjs` entrypoint and feature modules for commands/jobs |
| SQL / media | Feature directories under `databases/features/<feature>/migrations/` and `media/features/<feature>/`; declarative contracts remain at repository root (`openapi.json`, `media.spec.json`) |

### Workspace components, Go workspaces, and scoped grants

- Component discovery assigns stable IDs per component directory; when Go, Node.js, and Rust manifests are co-located, every ID is language-qualified (for example `root[go]`, `root[node]`, `root[rust]`) and aliases such as `root`, `.`, or the shared directory reject ambiguity. Language-aware tasks/LSPs filter eligible components before deciding ambiguity, and explicit LSP component selections must contain the requested file or are rejected with `invalid_target`.
- `go.work` is parsed with Go's official `golang.org/x/mod/modfile` (`ParseWork`). The parser requires a `go` directive, rejects `toolchain` and remote replacements, validates every `use` path and every local replacement in `go.work` and participating `go.mod` files, rejects absolute/parent/Windows-drive/backslash/colon paths, and requires a root/path `go.mod` for each local target. Validated `go.work`/`go.work.sum` SHA-256 digests are recorded on workspace snapshots, job records, verification receipts, and manifest/SBOM digests; invalid `go.work` fails closed across jobs, Make tasks, LSP, and verification.
- Execution grants persist an optional `component` scope bound to one resolved component ID. Admission (including automatic dev-session selection, which filters every eligibility dimension and deterministically prefers an exact component grant over a broad fallback), LSP reauthorization, and audit events enforce and record it: a component-scoped grant cannot execute another component or run project-wide verification. Legacy/flat grants and project-wide grants omit `component` and remain compatible with component-aware requests; callers must explicitly choose project-wide scope rather than relying on implicit expansion. IDE/HTTP/MCP request contracts carry canonical component IDs. Component scope authorizes the task/command target within the shared sandboxed repository; it is not separate filesystem or OS isolation between components in a monorepo.

Repository-owned instructions are resolved root-to-target (deeper overrides broader; `AGENTS.override.md` supersedes `AGENTS.md` in the same directory) and take precedence over Workspace defaults for target files, while platform security/authorization constraints always remain authoritative. Instruction files are preserved byte-for-byte on import, checkout, checkpoint, pull/push, and resume.

![Studio model (Data, Logic, Interface) compiling through the Go codegen engine into React/Vite frontend, Node.js backend with OpenAPI 3.1, Next.js full-stack, and SQL database migrations](assets/diagrams/generated-code-pipeline.svg)

## Frontend (`React + Vite + Tailwind + shadcn/ui`)

```text
src/
├── features/<feature>/
│   ├── pages/         # Route screens
│   ├── components/    # Feature UI blocks
│   ├── actions/       # Client actions
│   ├── types/         # Typed models
│   └── index.ts       # Barrel export
├── shared/            # Cross-feature UI, actions, services, lib
└── main.tsx
```

## Backend (`Node.js Express / Fastify / Hapi` vs `NestJS`)

```text
src/
├── features/<feature>/   # NestJS: modules/<feature>/
│   ├── entities/         # Table definitions
│   ├── queries/          # SQL / Aggregate queries
│   ├── structures/       # DTOs (NestJS: dto/)
│   ├── repository/       # Data access
│   ├── actions/          # Business flows (NestJS: services/)
│   ├── workflows/        # Multi-step flows
│   ├── timers/           # Scheduled jobs
│   └── index.ts
├── handlers/             # HTTP routes + OpenAPI 3.1.0 (/openapi.json, /docs)
├── infra/                # RFC 9457, W3C Trace Context, OWASP, logger
└── shared/               # NestJS: common/
```

## Full-Stack (`Next.js App Router + Native SQL`)

```text
src/
├── app/<route>/page.tsx  # Thin route wrappers
├── features/<feature>/   # Domain UI, actions, queries, types
├── infra/                # Error, trace, security, structured logs
└── shared/               # Shared components & utilities
```

## Built-In Infrastructure

| Standard | Included in `src/infra/` |
| --- | --- |
| **RFC 9457** | `application/problem+json` errors with `errors[]` pointers on `422` |
| **W3C Trace Context** | `traceparent` + `X-Request-Id` propagation |
| **OpenAPI 3.1.0** | `GET /openapi.json` and Scalar interactive `GET /docs` |
| **OWASP baseline** | Security headers, strict body limits, no framework fingerprinting |
| **ISO 8601 UTC** | Structured JSON logs with trace correlation |
