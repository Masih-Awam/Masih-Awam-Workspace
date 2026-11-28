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
- **YAGNI**: no abstraction, config, or feature for a need that does not exist yet. Do NOT build the backend or any AI feature until the user asks.
- **DRY**: one source of truth per concept (model types in one place, one registry file each for nodes, widgets, and stacks, theme tokens in one place).

## 5. Frontend Rules (`apps/`)

- **UI is shadcn/ui only** (style `new-york`) + Tailwind v4 + lucide. Do NOT add another UI kit.
- **State is Zustand.** One store per domain; components read the store through selectors.
- **UI language is English only.** No i18n library. The app supports **dark and light** mode.
- `web/` is the landing page and docs. Product code lives in `apps/`, never in `web/`.
- Go rules (`gofmt`, `go vet`, `golangci-lint`, `govulncheck`, `go test -race`) are added to the pre-push gates when the backend phase starts.
