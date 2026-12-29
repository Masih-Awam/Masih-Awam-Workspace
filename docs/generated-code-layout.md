# Generated Code Layout

Every Studio model compiles into idiomatic, feature-based source code for your chosen stack.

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
