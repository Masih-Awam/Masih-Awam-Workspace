# Generated Code Layout

All generated apps group domain code by **Studio folder (feature-based)** while following each framework's idiomatic layout.

## Directory Trees

### UI/UX Prototype (`stackId: html`)

```text
├── index.html                  # Gallery linking all screens
├── manifest.json               # Screen/route index for AI & Frontend refs
├── server.mjs                  # Static preview server
└── screens/
    └── <folder>/
        └── <screen>.html       # Standalone raw HTML5 (verbatim)
```

### Frontend (`React + Vite + Tailwind`)

```text
src/
├── features/
│   └── <feature>/
│       ├── pages/              # Route screens
│       ├── components/         # Feature blocks
│       ├── actions/            # Screen/block-owned client actions
│       └── types/              # Feature structures
├── shared/
│   ├── pages/                  # Root-level screens
│   ├── components/             # Shared blocks & UI kit
│   ├── actions/                # Shared client actions
│   ├── services/               # Backend API clients
│   ├── types/                  # Shared structures
│   └── lib/                    # Runtime helpers & auth
└── test/                       # Vitest unit tests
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
