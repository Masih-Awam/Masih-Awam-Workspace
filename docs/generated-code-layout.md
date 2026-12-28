# Generated Code Layout

All Low-Code generated apps group domain code by **Studio folder (feature-based)** while following each framework's idiomatic layout. Generated projects are separate from the Go-based Workspace app itself.

```mermaid
flowchart LR
  S["Screens, Blocks & UI Components"] --> P["src/features/*/pages|components · src/shared · src/screens (Next.js)"]
  F["Actions, Structures & Backend Logic"] --> R["src/features/*/actions|types · src/handlers · src/lib (Next.js)"]
  M["Assets (Images · Models · Scripts · Styles)"] --> Pub["public/assets/ · public/prototype.css · motion-libs.js"]
  T["TestSuites (AAA)"] --> Ts["tests/ (Vitest + optional Playwright)"]
```

## Output by Stack

| Kind / framework | Key generated paths | Notes |
| --- | --- | --- |
| **Frontend — React + Vite** | `src/features/<feature>/{pages,components,actions,types}/`, `src/pages/`, `src/actions/`, `src/shared/{components,services,types,lib,runtime}/`, `public/`, `tests/` | `npm run typecheck`, `lint` (Biome), `test` (Vitest), `build`; optional Playwright when interactive steps exist |
| **Backend — Express / Fastify / Hapi** | `src/features/<feature>/{entities,queries,structures,repository,actions,workflows,timers}/`, `src/shared/`, `src/infra/`, `src/handlers/`, `migrations/`, `tests/`, `openapi.json` | `src/features/index.ts` + per-feature barrels; `GET /openapi.json` and Scalar `GET /docs` |
| **Backend — NestJS** | `src/modules/<feature>/{entities,queries,dto,repository,services,workflows,timers}/`, `src/common/`, `src/infra/`, `src/handlers/`, `migrations/`, `tests/`, `openapi.json` | Same feature grouping; NestJS idioms (`dto/`, `services/`, `@Controller`/handlers) |
| **Full-stack — Next.js App Router** | `src/app/{layout.tsx,globals.css,[[...slug]]/page.tsx,api/**/route.ts}`, `src/components/WorkspaceApp.tsx`, `src/lib/server-actions.ts`, `src/features/**`, `src/screens/`, `src/shared/runtime/`, `src/model.ts`, `src/infra/`, `migrations/` | Reuses React UI runtime + Node backend emitters; Route Handlers generated only for explicit Exposed Services plus `/api/health`; Vitest `tests/fullstack.test.ts` |
| **Database** | Versioned `*.up.sql` / `*.down.sql` + Migration Journal generated at publish time | PostgreSQL / MySQL / MariaDB / SQLite schema from Studio entities |

## Frontend (`React + Vite + Tailwind + shadcn/ui`)

```text
├── biome.json                  # Biome format & lint config
├── index.html                  # Vite entry (theme-init.js, prototype.css when configured)
├── package.json / tsconfig.json / vite.config.ts / vitest.config.ts / server.mjs
├── playwright.config.ts        # Only when interactive browser steps exist
├── public/
│   ├── theme-init.js           # FOUC-free light/dark bootstrap
│   ├── prototype.css           # Custom CSS when configured by the project
│   ├── motion-libs.js          # GSAP/Three.js runtime helpers when motionScript exists
│   └── assets/                 # Bundled images, .glb models, scripts, SVGs, fonts
├── src/
│   ├── features/<feature>/     # Studio-folder grouping
│   │   ├── pages/ components/ actions/ types/  (+ index.ts barrel)
│   ├── pages/                  # Root screens index and pages
│   ├── actions/                # Shared client action index
│   ├── components/             # Shared UI components
│   ├── shared/
│   │   ├── lib/env.ts · services/api.ts · types/{screen,variables}.ts
│   │   └── runtime/            # Design-system-agnostic UI & flow runtime
│   │       ├── app.tsx · render.tsx · render-parts.tsx · flow.ts · expression.ts
│   │       ├── headless.ts · store.ts · ui-renderer.tsx · ui-display.tsx
│   │       ├── ui-display-parts.tsx · ui-forms.tsx · ui-form-parts.tsx
│   │       └── ui-layout-parts.tsx · ui-utils.ts
│   ├── model.ts / App.tsx / main.tsx / index.css / vite-env.d.ts
└── tests/
    ├── runtime.test.tsx        # Baseline runtime & SSR smoke checks
    ├── frontend.test.ts        # Generated AAA unit tests (shared + owned actions)
    └── frontend.e2e.spec.ts    # Optional Playwright spec for interactive steps
```

## Backend (`Node.js Express / Fastify / Hapi` vs `NestJS`)

```text
Express / Fastify / Hapi               NestJS
├── src/features/<feature>/            ├── src/modules/<feature>/
│   ├── entities/ queries/             │   ├── entities/ queries/
│   ├── structures/ repository/        │   ├── dto/ repository/
│   ├── actions/ workflows/ timers/    │   ├── services/ workflows/ timers/
│   └── index.ts                       │   └── index.ts
├── src/shared/  (unfoldered)          ├── src/common/  (unfoldered)
├── src/infra/   (RFC9457, Trace,      ├── src/infra/   (RFC9457, Trace,
│                 OpenAPI, security)   │                 OpenAPI, security)
├── src/handlers/ (routes + timers)    ├── src/handlers/ (controllers/routes)
├── migrations/  (up/down SQL + journal)  migrations/
├── openapi.json                       ├── openapi.json
└── tests/{infra,data,repository,logic,handlers}/  tests/
```

## Full-Stack (`Next.js App Router + Native SQL`)

```text
├── next.config.ts / postcss.config.mjs / tsconfig.json / biome.json / vitest.config.ts
├── src/
│   ├── app/
│   │   ├── layout.tsx · globals.css
│   │   ├── [[...slug]]/page.tsx        # Thin App Router entry -> WorkspaceApp
│   │   └── api/health/route.ts        # Plus api/<service>/<operation>/route.ts for explicit Exposed Services
│   ├── components/WorkspaceApp.tsx    # "use client" bridge to shared runtime
│   ├── lib/server-actions.ts          # "use server" Server Actions
│   ├── features/** · screens/ · shared/** · model.ts · infra/
│   └── shared/runtime/**              # Reused React runtime + flow/expression engine
├── migrations/                        # Native SQL (pg / mysql2)
└── tests/fullstack.test.ts
```

## Built-In Backend Infrastructure (`src/infra/`)

| Standard | Implementation |
| --- | --- |
| **RFC 9457** | `application/problem+json` errors (`4xx`/`5xx`, §3.2 `errors[]` JSON Pointers) via `problem.ts` |
| **W3C Trace Context** | `traceparent` + `X-Request-Id` propagated via `context.ts` (`AsyncLocalStorage`) |
| **Structured Logs** | JSON logs with ISO 8601 UTC timestamps, `trace_id`, `span_id`, `request_id` |
| **OWASP Headers** | `nosniff`, `DENY`, `no-referrer`, no-store, `x-powered-by` disabled via `security.ts` |
| **OpenAPI 3.1.0** | `GET /openapi.json` contract + interactive Scalar explorer at `GET /docs` (`openapi.ts`, scoped CSP on `/docs`) |
| **Barrel exports** | Every generated feature/module/shared/common/infra directory includes `index.ts` |
