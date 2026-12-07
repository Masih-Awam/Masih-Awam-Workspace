# Masih Awam Workspace — Repository Rules

## Test Organization

- Put all automated tests, including unit, integration, and end-to-end tests, in a `test/` directory at the root of the application they cover. For an application at the repository root, use the repository's root `test/` directory. For applications in subdirectories, place `test/` inside that application directory.
- Mirror the relevant source structure under `test/` where practical. Keep test files out of source directories.
- Update test-runner and type-checker configuration when moving or adding tests so they remain discoverable and checked.

Rules for all agents working in **Masih Awam Workspace** (the agentic AI coding workspace sub-app of **Masih Awam**, part of the ecosystem unified by `Masih Awam Hub`).

## 1. Mandatory Asset Generation Engine (Molab Only)

- **ALL image and video asset generation MUST run on Molab** (`marimo-pair`).
- **NEVER** fall back to the built-in `image-generator` subagent or skill.
- **Two Dedicated Notebooks**: Always use the dedicated Molab notebook for each media type:
  1. **Image Generation Notebook** — for all still images, illustrations, key visuals, thumbnails, and posters.
  2. **Video Generation Notebook** — for all generated video clips and motion assets.
  Never assume a single notebook handles both, and never run an image pipeline on the video notebook or vice versa.
- **Image-First Gate Before Video Generation (Mandatory)**: NEVER generate a video directly on the Video Generation Notebook (MiniMax H3) without prior user confirmation. Because video generation is slow and regenerating mismatched clips wastes time, you MUST always follow this sequence:
  1. Generate the still image / keyframe first using the Image Generation Notebook.
  2. Mount it in the UI and/or show it to the user for visual review.
  3. **Wait for explicit user approval** before running the Video Generation Notebook.
- **Rotating URLs & Tokens**: Molab notebook URLs and tokens **rotate regularly** across sessions. Never assume a previously used URL or token is still valid, never guess or fabricate credentials, and never commit Molab URLs or tokens into the repository.
- **Blocker Protocol**: If a Molab notebook cannot be reached or fails to generate an asset — including **expired/invalid token**, **dead/unreachable link or URL**, VRAM full, gated model `403`, missing pipeline, or server unavailable — **STOP immediately and report the exact blocker** to the user (clearly stating which notebook — Image or Video — failed and the exact error/symptom) so the user can supply a fresh URL/token or resolve the blocker. Never silently switch engines or substitute placeholder assets.
- **Notebook Integrity**: Never edit `/marimo/notebook.py` on Molab unless explicitly instructed by the user.

## 2. Strict Scope & Visual Discipline

- **Do NOT modify UI layout, component structure, brand logos, or typography** unless the user explicitly asks for UI/layout changes. When asked to replace assets, replace only the asset files.
- **Hard Visual Bans**:
  - NEVER use generic purple/cyan neon mesh gradients, floating glowing blobs, or decorative glassmorphism.
  - NEVER use raw Unicode emoji icons in UI.
  - NEVER allow gibberish text, fake runes, or illegible scribbles inside generated illustrations.

## 3. Mandatory Pre-Push Quality Gates

Before running any `git push`, ALL four gates below MUST pass cleanly with zero exceptions:

1. **Zero Vulnerabilities (`npm audit`)**: Run `npm audit` and resolve every vulnerability or security warning before pushing.
2. **Zero Linter & TypeScript Warnings/Errors (`npm run lint` & `npm run build`)**: Run `npm run lint` (`--max-warnings 0`) and `npm run build` (`tsc -b && vite build`, or the project's equivalent typecheck and build command). Fix every warning and error before pushing.
3. **Zero Unused Code, Files, Assets, or Dependencies**: Audit and delete any unused code, exports, imports, files, `public/` assets, legacy folders, or npm packages before pushing.
4. **Zero OWASP Security Violations**: Perform a security review of all changed and existing code against **OWASP Top 10** risks before every push — verify zero XSS/injection sinks (`dangerouslySetInnerHTML`, `innerHTML`, `document.write`, `eval`, `new Function`, unvalidated `javascript:` URLs), zero hardcoded secrets/tokens/Molab URLs/API keys/credentials, safe external link attributes (`rel="noopener noreferrer"` with `target="_blank"`), strict input validation, and no broken access control or insecure data exposure. Fix every security finding before pushing.
5. **Max File Length (800 Lines)**: Every source and test file MUST be **at most 800 lines** (physical line count, excluding lockfiles and binary assets). If a file approaches or exceeds 800 lines, split it into cohesive modules by responsibility. Enforced via ESLint `max-lines` (`max: 800, skipBlankLines: false, skipComments: false`) in TS/TSX and line-count gate in Go.

## 4. Mandatory Code Architecture

- **Clean Architecture**: dependencies point inward only: `components (UI) -> store/hooks -> domain`. `domain/` holds types and **pure functions** with no React or Zustand imports, so it can be tested without rendering and later ported to Go.
- **SOLID**: one responsibility per component or function. Extend through **registries** (a new node, widget, or stack is one new entry, never a scattered `switch`). Keep props small and specific.
- **YAGNI**: no abstraction, config, or feature for a need that does not exist yet. Do NOT build any AI feature until the user asks; the one that exists is the Masih Awam assistant, which runs on Masih Awam Nexus (the Workspace only links each user's account and relays chat; see `backend/README.md`). The backend is in scope only as far as the user has asked for it (currently: login, testing a project's database connection, creating its tables in PostgreSQL, and the assistant link).
- **DRY**: one source of truth per concept (model types in one place, one registry file each for nodes, widgets, and stacks, theme tokens in one place).

## 5. Frontend Rules (`apps/`)

- **UI is shadcn/ui only** (style `new-york`) + Tailwind v4 + lucide. Do NOT add another UI kit.
- **General Design System for Generated Frontend / Full-stack Code**: Standalone Design System projects are removed from the wizard; every generated Frontend or Full-stack app auto-generates its UI kit using the **shadcn + Tailwind CSS v4** (`@theme`, OKLCH semantic tokens) ecosystem:
  - **React / Next.js**: `shadcn/ui` (Radix UI / Base UI)
  - **Vue / Nuxt**: `shadcn-vue` (Reka UI)
  - **Svelte / SvelteKit**: `shadcn-svelte` (Bits UI)
- **State is Zustand.** One store per domain; components read the store through selectors.
- **UI language is English only.** No i18n library. The app supports **dark and light** mode.
- `web/` is the landing page and docs. Product code lives in `apps/`, never in `web/`.
- **Containers.** `compose.yaml` runs two small distroless images (no shell, non-root, read-only): `app` (the root `Dockerfile`: the backend with the built `apps/` inside) and `sandbox` (`Dockerfile.sandbox`: the connector runtime). The app never opens a project's database: it asks the sandbox. New engines, languages or toolchains belong in the sandbox as connectors that are bundled but not installed by default, never in the app image.
- **One port.** `apps/` is built as a static SPA (`npm run build`) and the Go backend in `backend/` serves it together with the API. Never give `apps/` its own server, container or port outside local `vite` development, and never point the app at a second origin: it uses its own origin as the identity provider.

## 6. Backend Rules (`backend/`)

- Go + Fiber + GORM, database-agnostic (no driver-specific SQL outside `internal/store/db.go`). SQLite is the default and must run with the WAL journal.
- Clean Architecture again: `domain` and `oidc` know nothing about Fiber or GORM; `store` and `http` plug in at the edges.
- The Workspace app authenticates with one `HttpOnly` session cookie and never holds a token: no tokens in JavaScript, `localStorage` or `sessionStorage`. Every state-changing `/api` route uses the `sameOriginJSON` guard (JSON only, same origin).
- Browser storage is being emptied step by step, login first. Auth already keeps nothing there. A project's database password is already write-only: it lives encrypted in the sandbox and the Data tab reads real rows. Projects (`mawam.projects`) now live in the Go backend via `/api/projects`. Still in `localStorage` for now: `mawam.theme`. The planned next step is service credentials write-only with the Run engine moving to the backend. Do not put new data in browser storage, and never add credentials to it.
- Other apps use this server as SSO through OIDC authorization code + PKCE (S256 only). There is **no registration**: accounts are provisioned, and the default administrator is documented in `backend/README.md`.
- A connector is a separate program (`cmd/connector-<engine>`) that speaks `internal/connector/protocol` and sees only its two limits; the sandbox installs, updates and runs it. Never let the browser or the app run a connector or open a project database directly.
- Anything that changes a database must build its SQL on the server from the table model (never accept SQL from the browser), quote every identifier, check every default value against its column type, run in one transaction, show a preview the user confirms first (with explicit confirmation for destructive drops), and record every 1-Click Publish in the Migration Journal with rollback SQL.
- Extra pre-push gates for Go, all clean: `gofmt -l .` (no output), `go vet ./...`, `golangci-lint run`, `govulncheck ./...`, `go test -race ./...`.

## 7. Mandatory Infrastructure Standards (Go Backend & Generated Code)

Both the Go backend (`backend/internal/http/`) and all generated backend code (`backend/internal/codegen/` -> `src/infra/`) MUST strictly enforce these four standards without exception:

- **RFC 9457 (Problem Details for HTTP APIs)**:
  - All HTTP error responses MUST use `Content-Type: application/problem+json; charset=utf-8` with `type`, `title`, `status`, `detail`, `instance`, plus extension fields `code`, `error` (backward-compatible slug), `traceId`, `requestId`, and `timestamp` (ISO 8601 UTC).
  - `422 Unprocessable Entity` validation errors MUST support the RFC 9457 §3.2 `errors` extension array (`[{ pointer, detail, code? }]` using RFC 6901 JSON Pointer) in both runtime responses and OpenAPI `ValidationProblemDetails` schema.
  - Full `5xx` taxonomy MUST be supported and explicitly mapped: `500 Internal Server Error`, `502 Bad Gateway` (upstream invalid response/reset), `503 Service Unavailable` (dependency down + `Retry-After: 30`), and `504 Gateway Timeout` (upstream/DB timeout), alongside `4xx` (`400`, `401`, `403`, `404`, `409`, `422`, `429` + `Retry-After: 60`).
  - In production, `5xx` `detail` MUST be sanitized so internal errors, SQL queries, credentials, and stack traces never leak to callers.
- **W3C Trace Context & Request Correlation**:
  - Every HTTP request/response MUST parse, propagate, or initialize the W3C `traceparent` header (`00-<32hex traceId>-<16hex spanId>-<2hex flags>`, preserving `traceId` and rotating `spanId`) and `X-Request-Id`.
  - Context MUST propagate across async boundaries (`AsyncLocalStorage` in Node.js; `context.Context` / Fiber locals in Go) and be included in outbound calls and logs.
- **ISO 8601 UTC Timestamps**:
  - All structured JSON logs (`timestamp`, `level`, `message`, `trace_id`, `span_id`, `request_id`) and Problem Details `timestamp` fields MUST use ISO 8601 UTC (`YYYY-MM-DDTHH:mm:ss.sssZ`).
- **OWASP Security Baseline**:
  - Always emit `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`, `Permissions-Policy`, `Strict-Transport-Security`, `Content-Security-Policy`, and `Cache-Control: no-store` on API routes.
  - Disable framework fingerprinting (`ServerHeader: ""` in Fiber, `app.disable("x-powered-by")` in Express) and enforce request body size limits.
- **Barrel Pattern**:
  - Every generated feature/module/shared/infra directory (including `src/infra/index.ts`, `src/features/*/index.ts` or `src/modules/*/index.ts`, `src/shared/index.ts` or `src/common/index.ts`) MUST include an `index.ts` barrel export.
- **OpenAPI 3.1.0 API Contract & Interactive Docs (Mandatory Across All Languages/Stacks)**:
  - Every generated backend — regardless of target language or framework (Node.js, Go, Python, Rust, PHP, etc.) — MUST emit an **OpenAPI `3.1.0`** specification (`openapi.json`, JSON Schema Draft 2020-12) mapped 1:1 from Studio handlers, entities, structures, workflows, and security schemes (`bearerAuth`).
  - Per-operation error responses MUST be derived 1:1 from each endpoint's transitive flow graph (`raiseException`, auth middleware `401`, RBAC `checkRole`/`AuthRole` `403`, JSON body `400`, baseline `500`, and `502`/`503`/`504` ONLY when outbound external HTTP calls or explicit raises exist — never blindly stamped onto every endpoint), and `components.responses` MUST only emit referenced RFC 9457 `ProblemDetails` (`application/problem+json`) responses.
  - Every generated HTTP server MUST expose `GET /openapi.json` (the raw OpenAPI 3.1.0 JSON contract) and `GET /docs` (Scalar API Reference interactive explorer) with a scoped CSP for `/docs` while keeping strict OWASP headers on all API routes.

## 8. Mandatory Feature-Based & Framework-Standard Foldering (Generated Code)

- All generated Frontend, Backend, and Full-stack code MUST organize domain elements by Studio user folder (`ir.FolderPath(folderId)`) into **feature-based** directories while strictly following each framework's idiomatic layout:
  - **React (Vite SPA)**: `src/features/<feature>/{pages,components,actions,types}/` + `src/shared/{pages,components,actions,services,types,lib}/`.
  - **File-based routing FE frameworks** (Next.js `src/app/<route>/page.tsx`, Nuxt `pages/`, SvelteKit `src/routes/`): thin framework route entry files rendering components imported from `src/features/<feature>/`.
  - **Node.js Express / Fastify / Hapi**: `src/features/<feature>/{entities,queries,structures,repository,actions,workflows,timers}/` + `src/shared/` + `src/infra/` + `src/handlers/`.
  - **Node.js NestJS**: `src/modules/<feature>/{entities,queries,dto,repository,services,workflows,timers}/` + `src/common/` + `src/infra/` + `src/handlers/`.
  - **Future Backend Frameworks**: Go (`internal/features/<feature>/`), Python FastAPI (`app/features/<feature>/`), Spring Boot (package-by-feature), .NET (`Features/<Feature>/`).
- Cross-cutting HTTP infrastructure (RFC 9457, W3C Trace Context, OWASP, structured logger) remains in `src/infra/`. Elements without a Studio folder are placed in `src/shared/` (or `src/common/` for NestJS).

## 9. UI/UX Prototype Mode (`kind: "uiux"`, `stackId: "html"`)

- **Pure Editable HTML5**: `ScreenElement.html` stores raw HTML5/CSS/JS; `codegen/uiux.go` emits `sc.HTML` verbatim to `screens/<folder>/<slug>.html` alongside `index.html`, `manifest.json`, and `server.mjs`.
- **Studio UX**:
  - Center canvas (`UiuxHtmlEditor.tsx`) is a **clean full-width live preview** (minimal toolbar + viewport switcher + `Full UI` link; no `"Unrestricted"` badge or split code pane).
  - Raw HTML editing lives in the right `Properties` panel under the `HTML` tab (`PropertiesPanel.tsx`).
  - Left `TOOLBOX` auto-collapses for `project.kind === "uiux"`.
- **Preview Isolation & Navigation**:
  - `/api/runtime/*` and `/api/runtime/_preview-shell` use `runtimeCSP` (allowing `https:` scripts, styles, fonts, animations, media, inline `<script>`/`<style>`, `data:`, `blob:`, and `X-Frame-Options: SAMEORIGIN`) while `spaCSP` keeps `script-src 'self'`.
  - `_preview-shell` intercepts relative `.html` link clicks inside `srcdoc` and posts `preview-navigate` to `UiuxPreviewFrame`, which resolves the target screen in both `StandalonePreviewPage` (`Full UI`) and `UiuxHtmlEditor` (`openElement`).

## 10. Documentation Style

- `AGENTS.md` is the detailed engineering rulebook for AI agents.
- `README.md` and `docs/` are **human guides**: keep them **diagram-first** (Mermaid + directory trees), concise, and scannable (bullet points and tables; avoid long prose paragraphs).

## 11. UI Copy & Default Language

- **Default app language is English (`en`)**: all Workspace UI copy in `apps/src/` and `backend/` (labels, buttons, placeholders, tooltips, empty states, status banners, and error messages) MUST be written in clear, natural English — never Indonesian — regardless of the language used in conversation with the user.

## 12. Proprietary Harness Boundary (Public Repo Security)

- **`Masih-Awam-Workspace` is a public repository** and MUST remain strictly a **thin client** for AI features.
- **NEVER place proprietary AI harness logic in this repo**:
  - No system prompts, persona instructions, handoff/continuation/fix prompt strings, or prompt templates.
  - No agent routing heuristics, multi-batch continuation loops, or LLM orchestration logic.
  - No internal Nexus protocol XML tags (`<continue>`, `<generate_image>`), image-generation pipelines, or model-runner code.
- **What belongs here**: pure client UX and project mechanics (Floating Assistant UI, Full-UI Forensic Annotation, `_preview-shell`, `<screen>`/`<questions>`/`<spec>` rendering, and raw `uiuxScreenIssues` data passed via opaque `action` signals to Nexus).
