# Generated Code Layout

All generated apps group domain code by **Studio folder (feature-based)** while following each framework's idiomatic layout.

```mermaid
flowchart LR
  S["Screens & Blocks"] --> P["src/pages/ · src/features/*/"]
  A["Actions & Structures"] --> R["src/actions/ · src/shared/runtime/ui-*"]
  M["Assets (Images · 3D · Scripts)"] --> Pub["public/assets/ · public/prototype.css"]
  T["TestSuites (AAA)"] --> Ts["tests/ (runtime.test.tsx · frontend.test.ts)"]
```

## Directory Trees

### Frontend (`React + Vite + Tailwind`)

```text
├── biome.json                      # Biome format & lint config
├── public/
│   ├── prototype.css               # Custom CSS keyframes & surface rules
│   ├── theme-init.js               # FOUC-free light/dark theme bootstrap
│   └── assets/                     # Bundled images, 3D .glb models, scripts & SVGs
├── src/
│   ├── features/<feature>/
│   │   ├── pages/                  # Route screens
│   │   ├── components/             # Feature blocks
│   │   ├── actions/                # Screen/block-owned client actions
│   │   └── types/                  # Feature structures
│   ├── pages/                      # Root-level screens (e.g. Home.tsx)
│   ├── actions/                    # Shared client actions
│   └── shared/
│       ├── services/               # Backend API clients
│       ├── types/                  # Shared structures
│       └── runtime/                # Design-system-agnostic UI & flow runtime
│           ├── app.tsx             # Router, globals & theme provider
│           ├── render.tsx          # Widget tree renderer (video, svg, dialog, if, in:<param>)
│           ├── flow.ts             # Client action flow executor & expression engine
│           ├── headless.ts         # Isolated AAA test runner (globals + owner locals)
│           ├── ui-renderer.tsx     # Agnostic component dispatch
│           ├── ui-display.tsx      # Display components (Card, Dialog, Tabs, Chart, etc.)
│           ├── ui-display-parts.tsx# Carousel, Chart, Command, Pagination, Toast
│           ├── ui-forms.tsx        # Form controls (Input, Checkbox, Select, Switch, etc.)
│           ├── ui-form-parts.tsx   # Calendar, Combobox, DatePicker, InputOTP, Table
│           ├── ui-layout-parts.tsx # Sidebar, AspectRatio, CodeBlock, Item, Empty
│           └── ui-utils.ts         # Variant helpers, cn(), & sanitization
└── tests/
    ├── runtime.test.tsx            # Baseline runtime & SSR smoke checks
    └── frontend.test.ts            # Generated AAA unit tests (shared + owned actions)
```

### Backend (`Node.js Express` vs `NestJS`)

```text
Express (src/features/)                NestJS (src/modules/)
├── infra/      (RFC9457, Trace, Docs) ├── infra/      (RFC9457, Trace, Docs)
├── handlers/   (HTTP routes)          ├── handlers/   (Controllers/Routes)
├── shared/     (Unfoldered elements)  ├── common/     (Unfoldered elements)
└── features/<feature>/                └── modules/<feature>/
    ├── entities/                          ├── entities/
    ├── queries/                           ├── queries/
    ├── structures/                        ├── dto/
    ├── repository/                        ├── repository/
    ├── actions/                           ├── services/
    ├── workflows/                         ├── workflows/
    ├── timers/                            ├── timers/
    └── index.ts                           └── index.ts
```

## Built-In Backend Infrastructure (`src/infra/`)

| Standard | Implementation |
| --- | --- |
| **RFC 9457** | `application/problem+json` errors (`4xx`/`5xx`, §3.2 `errors[]` JSON Pointers) |
| **W3C Trace Context** | `traceparent` + `X-Request-Id` propagated via `AsyncLocalStorage` |
| **Structured Logs** | JSON logs with ISO 8601 UTC timestamps, `trace_id`, `span_id`, `request_id` |
| **OWASP Headers** | `nosniff`, `DENY`, `no-referrer`, `no-store`, `x-powered-by` disabled |
| **OpenAPI 3.1.0** | `GET /openapi.json` + interactive Scalar explorer at `GET /docs` |
