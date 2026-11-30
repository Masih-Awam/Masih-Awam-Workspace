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

## 4. Mandatory Code Architecture

- **Clean Architecture**: dependencies point inward only: `components (UI) -> store/hooks -> domain`. `domain/` holds types and **pure functions** with no React or Zustand imports, so it can be tested without rendering and later ported to Go.
- **SOLID**: one responsibility per component or function. Extend through **registries** (a new node, widget, or stack is one new entry, never a scattered `switch`). Keep props small and specific.
- **YAGNI**: no abstraction, config, or feature for a need that does not exist yet. Do NOT build any AI feature until the user asks. The backend is in scope only as far as the user has asked for it (currently: login, testing a project's database connection, and creating its tables in PostgreSQL).
- **DRY**: one source of truth per concept (model types in one place, one registry file each for nodes, widgets, and stacks, theme tokens in one place).

## 5. Frontend Rules (`apps/`)

- **UI is shadcn/ui only** (style `new-york`) + Tailwind v4 + lucide. Do NOT add another UI kit.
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
