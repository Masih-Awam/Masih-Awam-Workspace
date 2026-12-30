# Generated Code Layout

Every Studio model compiles into idiomatic, feature-based source code for your chosen stack. New **High-Code** starter repositories use a language-native modular monorepo with feature boundaries, a concise root `AGENTS.md`, and a `README.md` layout diagram even when starting with one application; imported and existing repositories keep their own structure and instructions.

## High-Code Starter Repositories

| Profile family | Generated structure |
| --- | --- |
| Node.js / TypeScript | Root private `package.json` workspace + root `package-lock.json`, member under `apps/*` or `packages/*`, `src/app.mjs`/`app` composition root, `src/features/<feature>/` feature modules |
| React / Vite, Next.js | Root npm workspace; `apps/web/` member; feature components under `src/features/<feature>/`; Next.js `src/app/*` route entries stay thin |
| Go | Module with `cmd/<app>/main.go` entrypoint, `internal/app` composition, `internal/features/<feature>/` (or `features/<feature>/` for libraries); `go.work` only for validated multi-module coordination |
| Rust | Root Cargo workspace with real member crate(s) under `apps/*`, thin `main.rs`, `src/features/` modules; root `Cargo.lock` after authorized restore |
| Full-stack | Independent `apps/web` and `apps/api` components with native workspace/module discovery, root `openapi.json` contract, and root `Makefile` orchestration |
| CLI / worker | Root npm workspace with thin `bin/` or `src/index.mjs` entrypoint and feature modules for commands/jobs |
| SQL / media | Feature directories under `databases/features/<feature>/migrations/` and `media/features/<feature>/`; declarative contracts remain at repository root (`openapi.json`, `media.spec.json`) |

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
