# Masih Awam Workspace — Repository Rules

## Scope Distinction: `Workspace app` vs `Workspace projects`

- **`Workspace app`**: This repository's own application codebase (`backend/` Go server/CLI, `apps/` Studio SPA, `web/` landing & docs, `cli/` wrapper) — especially the Go backend and its unified runtime.
- **`Workspace projects`**: User-authored low-code models, generated code, databases, and runtime workloads managed inside the Studio sandbox (`~/.local/share/mawam/workspace-projects`, codegen output, and sandboxed apps).
- **Mandatory Disambiguation Gate (Fail-Closed)**: Whenever a user request is ambiguous about whether a change applies to **`Workspace app`** or **`Workspace projects`**, **STOP and ask** for clarification before modifying files so changes are never applied to the wrong target.

## Mandatory Go Backend & Toolchain Policy

- **Backend MUST be Go (`backend/`)**: All Workspace app backend logic and serving MUST run directly on Go (`cmd/mawam` / `scripts/serve-go.mjs`). **STRICTLY FORBIDDEN** to replace, proxy, or wrap the Go backend with Node.js/Express or any other language/runtime wrapper.
- **Install & Update Required Toolchains**: If **Go** or **Node.js** is missing or outdated relative to project requirements (`backend/go.mod` toolchain and current Node.js LTS supporting required `node:crypto` APIs such as `argon2Sync`), install or update them immediately before running builds or tests.

## Test Organization & Coverage

- **Go (`backend/`)**: Keep unit tests (`*_test.go`) alongside their respective packages so white-box testing never requires exposing private symbols solely for tests. Place Go integration and end-to-end tests in `backend/test/`. Write and maintain meaningful risk-based unit tests covering critical business/domain logic, auth/grant boundaries, validation/integrity, persistence/sync/rollback, security-sensitive behavior, state transitions, and regression fixes; numerical coverage is optional diagnostic tooling only on explicit user request.
- **JavaScript / TypeScript (`apps/`, `web/`, `cli/`)**: Place all automated unit, integration, and end-to-end tests in each sub-application's `test/` directory (`apps/test/`, `web/test/`, `cli/test/`), mirroring the source structure where practical. Keep test files out of `src/` and `bin/`. Write and maintain meaningful risk-based unit tests for critical behavior and regressions; numerical coverage is optional diagnostic tooling only on explicit user request (no mandatory percentage gate).
- **Integrity**: Never artificially inflate tests or metrics through meaningless assertions, exclusions, skipped tests, or weakened production logic. Update test-runner and type-checker configurations when moving or adding tests so they remain discoverable and checked.

Rules for all agents working in **Masih Awam Workspace** (the agentic AI coding workspace sub-app of **Masih Awam**, part of the ecosystem unified by `Masih Awam Hub`).

## 0. Mandatory Public Contribution Protocol

Applies to **every AI coding agent, automated agent, bot, and delegated subagent** working on `Masih-Awam-Workspace` (and mirrors the human workflow in `CONTRIBUTING.md`). Scope is `Masih-Awam-Workspace` only — never alter `Masih-Awam-Nexus` visibility, files, or contribution rules.

1. **Public Repository Preflight (Fail-Closed)**:
   - Identify the canonical upstream (`https://github.com/Masih-Awam/Masih-Awam-Workspace`) and actual push destination (including any fork).
   - Verify public visibility via GitHub metadata (`gh repo view OWNER/REPO --json nameWithOwner,visibility` or the authenticated GitHub API). Local directory names or remote URLs alone are NOT proof.
   - Proceed ONLY when visibility is confirmed `PUBLIC`. If `PRIVATE`, `INTERNAL`, unexpected, or unverifiable, **STOP immediately** and report the exact repository and blocker to the owner.
   - Never create, use, or push Workspace contributions to private remote repositories; never automatically change repository visibility; never publish credentials or secrets.
   - Preserve `LICENSE` and `NOTICE` unchanged. This public-remote gate is a Workspace contribution policy; AGPL-3.0-only obligations remain governed by `LICENSE` (including Sections 5, 6, and 13).
2. **Two-Branch Workflow (`main` + `dev`) — Review-First, CI-Last, Explicit Owner CI Authorization**:
   - **Explicit Owner Authorization for CI**: NEVER trigger, rerun, or enable automatic CI — including `workflow_dispatch`, re-running a workflow, changing workflow triggers, or any indirect/automated dispatch — unless the owner explicitly asks for that specific CI run. Independent implementation review approval does **NOT** authorize CI. Owner-requested unified CI (`.github/workflows/ci.yml`) runs every actual validation and release-gate check on GitHub-hosted runners, never on a Workspace project sandbox or owner infrastructure.
   - **Focused development verification**: During development run **targeted tests/typecheck only**. Do NOT run full suites or numeric coverage unless the owner explicitly requests it; there is no mandatory coverage percentage gate.
   - **STRICTLY FORBIDDEN before explicit independent implementation review approval**:
     - Opening or reopening a release PR (`dev` → `main`).
     - Triggering CI workflows or manually dispatching/rerunning GitHub Actions (unless the owner explicitly requested that exact run).
     - Running the full release quality-gate suite (unless the owner explicitly requests final verification).
     - Pushing intermediate changes to a branch that has an open release PR triggering CI (temporarily close an existing release PR without merging if rework is needed).
   - **During owner development**: run **focused tests only**, commit and push **directly to `dev`**, keep release PRs closed, update the original linked GitHub issue handoff (`CONTRIBUTOR — READY FOR REVIEW`) with the exact commit SHA and focused test results, and await independent implementation review.
   - **After explicit implementation approval (`REVIEWER — APPROVED` for the exact head SHA)**: open/reopen the release PR (`dev` → `main`) and merge through required PR protection without mandatory CI or an automatic duplicate full local suite. Then, only when the owner explicitly authorizes that specific run, dispatch the single manual `main` CI & Release workflow; it runs all checks and publishes only if every validation job and asset verification passes. Owner-requested final local gates or a `dev` validation dispatch are optional, never mandatory pre-merge blockers. Close completed issues after merge and authorized follow-through are complete.
   - **External / non-owner contributors**: MUST fork/branch from `dev` (`feat/<issue>-slug`, `fix/<issue>-slug`, or `docs/<issue>-slug`) and open a PR targeting **`dev`** with `Closes #<number>`, focused tests during development, `CONTRIBUTOR — READY FOR REVIEW` handoff comment, formal GitHub PR approval, and independent `REVIEWER — APPROVED` comment on the linked issue for the exact head SHA before merge. Owner-requested CI/final gates are optional and not mandatory merge blockers.
   - **Issues**: still record meaningful features, changes, and bugs in GitHub issues (one primary issue per coherent change).
   - **Protected `main` rules**: NEVER commit directly on `main`, push/force-push `main`, or bypass non-bypassable `main` rulesets (`id: 29077342`). The ruleset keeps PR-only merging, review-thread resolution, and deletion/non-fast-forward protection, with no `required_status_checks` (removed by owner policy). Owner release PRs (`dev` → `main`) may use the narrow approval-only PR-only bypass (`actor_id: 5`, `bypass_mode: "pull_request"`) after independent `REVIEWER — APPROVED` for the exact head SHA; pre-merge CI and full local gates are not mandatory. Releases remain gated by an owner-authorized manual `main` workflow run.
   - **Post-merge branch cleanup**: Once an external PR is merged into `dev`, delete the merged head branch immediately (`delete_branch_on_merge` + `git branch -d <branch>` + `git fetch --prune`). Keep only `main` and `dev` long-lived.
3. **GitHub Issue Documentation Standard**:
   - Write in concise English, **general to details, diagram first**: `Overview` → `Execution order — read first` → `Diagram` → `Scope and technical details` → `Acceptance criteria` → `Progress and verification`.
   - Never dump raw agent reasoning, long logs, secrets, or exploitable security details into public issues. Use private security reporting for sensitive vulnerabilities.
4. **Rule Compliance & Conflict Escalation**:
   - Read and follow every applicable section of `AGENTS.md` (architecture, foldering, `test/` placement, coding conventions, security/infra standards, asset rules, pre-push gates, and the 800-line file limit).
   - Never silently relax rules or perform unrelated refactors. If a rule conflicts with framework tooling or actual repository structure, stop and ask the maintainer.
   - See `CONTRIBUTING.md` for the human-facing workflow guide and copy-paste comment templates.
5. **Mandatory Contributor Handoff Comment**:
   - After implementation and verification (and after each material revision submitted for re-review), post a handoff comment on the **original linked GitHub issue** before requesting review. A PR description, commit message, checklist tick, or chat report alone is NOT sufficient.
   - First line MUST be `CONTRIBUTOR — READY FOR REVIEW` or `CONTRIBUTOR — BLOCKED`.
   - Follow a diagram-first, general-to-details structure in concise English (meaningful Mermaid diagram or directory tree before detailed explanation): (1) Overview & diagram, (2) Implementation details, (3) Verification (actual commands, results, CI links, acceptance criteria, limitations/blockers), (4) Traceability (branch, exact commit SHA, source permalinks, linked PR), (5) Standards & references (authoritative official docs/RFCs/OWASP/repo rules with exact section/version and why each applies; never invent sources; if no external standard applies, explain why and cite the relevant repository rule or tool docs).
6. **Mandatory Independent Reviewer Comment**:
   - Every reviewer (human or agent) MUST independently verify the linked issue's scope and acceptance criteria, read changed code and affected paths/tests, check repository rules, recheck repository visibility/authorization, and compare against authoritative standards — never rely solely on the contributor's summary.
   - Post a review comment on the **same original GitHub issue** (in addition to formal PR review) using exact first-line headings without round numbers: `REVIEWER — APPROVED`, `REVIEWER — CHANGES REQUESTED`, or `REVIEWER — BLOCKED`.
   - Follow the same diagram-first, general-to-details 5-part structure: (1) Verdict & diagram, (2) Findings, (3) Verification (distinguishing contributor-reported vs independently verified), (4) Required action (exact blockers/order/fix for rejected/blocked; rationale for approved), (5) Standards & references + reviewed PR and exact commit SHA.
   - Never invent test results, approve incomplete work, self-review a contribution as independent, add unrelated scope to block acceptance, bypass non-bypassable branch protection, or close an unmerged issue. Both owner-authored and external-contributor PRs require an independent `REVIEWER — APPROVED` issue comment for the exact head SHA (and external-contributor PRs also require formal GitHub approval) before merge. Once `REVIEWER — APPROVED` is posted and the PR is merged, ensure the merged head branch is deleted (`delete_branch_on_merge` + local `git branch -d <branch>`). Keep public comments free of secrets or exploitable security details.

## 1. Asset Generation Guidelines

- Visual assets for the workspace or landing page may be generated using the agent's built-in image-generation tools (`image-generator`).
- Save generated assets under the target app's `public/assets/` directory (e.g. `web/public/assets/`) and visually inspect every generated image before mounting it.
- Never commit hardcoded credentials, API keys, or secrets into the repository.

## 2. Strict Scope & Visual Discipline

- **Do NOT modify UI layout, component structure, brand logos, or typography** unless the user explicitly asks for UI/layout changes. When asked to replace assets, replace only the asset files.
- **Hard Visual Bans**:
  - NEVER use generic purple/cyan neon mesh gradients, floating glowing blobs, or decorative glassmorphism.
  - NEVER use raw Unicode emoji icons in UI.
  - NEVER allow gibberish text, fake runes, or illegible scribbles inside generated illustrations.

### Browser Automation for Visual Authoring

- When `mcp__cua_repl` browser automation fails with `gaas-browser node_repl sandbox cannot be disabled`, use Python Playwright with the installed Chromium as a browser-control fallback. Keep the browser context/session alive across incremental steps where possible.
- Playwright must interact with the rendered, visible UI controls. Do not replace visual authoring with REST/MCP calls, database manipulation, or injected screen, widget, binding, or flow definitions.
- This fallback was exercised in the Studio visual-authoring work for Issue #3 after the CUA browser runtime failed; it allowed the work to continue through actual Studio controls.

## 3. Focused Development Verification & Owner-Authorized Quality Gates

**When to run (Review-First, CI-Last — keep the dev loop light):**
- **During development**: do **NOT** run the full release quality-gate suite or numeric coverage, open/reopen a release PR, trigger/rerun CI workflows, manually dispatch GitHub Actions, or push to a branch with an active CI-triggering release PR. Run only **focused tests** that directly verify the change (plus a targeted typecheck if types changed), push to `dev` with release PRs closed, update the linked issue handoff with the exact SHA and focused test results, and await independent implementation review. Full suites and numeric coverage are run only when the owner explicitly requests them; there is no percentage coverage gate and no mandatory duplicate full local suite.
- **CI authorization & release gate**: independent implementation review approval does **NOT** authorize CI. Never trigger, rerun, or enable automatic CI unless the owner explicitly asks for that specific run. The single manual unified workflow (`.github/workflows/ci.yml`, `workflow_dispatch` only) runs every actual validation and release-gate check on GitHub-hosted runners, never in a Workspace project sandbox or on owner infrastructure. There are no required branch status checks and no commit-status reporter (`statuses: write` is not requested); merge is review-gated. A `dev` dispatch is optional validation-only; a `main` dispatch runs all checks and automatically publishes a release only if every check, build, smoke verification, and asset check passes. See [docs/ci-and-releases.md](docs/ci-and-releases.md).
- **Review-first merge, then authorized release**: after independent implementation approval (`REVIEWER — APPROVED` for the exact head SHA), open/reopen the release PR (`dev` → `main`) and merge through required PR protection without mandatory CI or duplicate full local gates. After merge, only an explicit owner-authorized manual `main` dispatch runs the full check/build/verification gates and publishes only on complete success; any failure stops without a tag or release.

**Three distinct lanes — keep them separate:**

| Lane | Trigger | Compute | Gates / output |
| --- | --- | --- | --- |
| **Ordinary focused development** | Routine edits, checkpoints, PR to `dev` | Agent-owned compute or local workspace | Targeted tests/typecheck for the change; independent review/merge; no automatic full suite, coverage, OSV, install, build, or CI |
| **Explicit project publication / verification** | User explicitly requests publish/verify for a Workspace project | Existing project sandbox verifier (Low-Code 1-Click Publish/`project_verify_publish` on HTTP MCP) or server-side trusted verification (`source_verify`; High-Code remains fail-closed on `trusted_evidence_boundary`) | Existing project gates: validation 0 errors/warnings, codegen, build, lint, critical tests with meaningful assertions, security/browser/attestation gates as applicable; numerical coverage is diagnostic only, not a mandatory percentage gate |
| **Owner-authorized repository CI & Release** | Owner explicitly authorizes that specific manual `workflow_dispatch` on `main` (or optional `dev`) | GitHub-hosted runners | Full repository checks, build/smoke verification, and (on `main`) the six-asset AMD64 release contract only if every gate passes |

Background realtime sync never triggers any of these lanes; invalidation events only refresh visible state.

When full local verification is explicitly requested by the owner (not mandatory for merge), or inside the manual CI workflow, the full gate set is:

1. **Zero Vulnerabilities (`npm audit`)**: Run `npm audit` and resolve every vulnerability or security warning before shipping.
2. **Zero Linter & TypeScript Warnings/Errors (`npm run lint`, `npm run typecheck`, `npm run build`)**: Run `npm run lint` (`--max-warnings 0`), `npm run typecheck` (app + test TS projects), and `npm run build` (app-only incremental typecheck + Vite production build + content-aware sync + Go binary). Fix every warning, typecheck error, or build error before shipping.
3. **Zero Unused Code, Files, Assets, or Dependencies**: Audit and delete any unused code, exports, imports, files, `public/` assets, legacy folders, or npm packages before shipping.
4. **Zero OWASP Security Violations**: Perform a security review of all changed and existing code against **OWASP Top 10** risks before every push — verify zero XSS/injection sinks (`dangerouslySetInnerHTML`, `innerHTML`, `document.write`, `eval`, `new Function`, unvalidated `javascript:` URLs), zero hardcoded secrets/tokens/API keys/credentials, safe external link attributes (`rel="noopener noreferrer"` with `target="_blank"`), strict input validation, and no broken access control or insecure data exposure. Fix every security finding before pushing.
5. **Max File Length (800 Lines)**: Every source and test file MUST be **at most 800 lines** (physical line count, excluding lockfiles and binary assets). If a file approaches or exceeds 800 lines, split it into cohesive modules by responsibility. Enforced via ESLint `max-lines` (`max: 800, skipBlankLines: false, skipComments: false`) in TS/TSX and `node scripts/check-max-lines.mjs` gate in Go/TS.
6. **Performance & Async Loading-State Compliance**: Enforce all demand-driven loading, skeleton/error/refresh state, request cancellation/deduplication, visibility-aware polling, and regression/network-trace gates in **Section 5a** across `apps/`, `web/`, generated UI templates, and backend APIs serving UI.

## 4. Mandatory Code Architecture

- **Clean Architecture**: dependencies point inward only: `components (UI) -> store/hooks -> domain`. `domain/` holds types and **pure functions** with no React or Zustand imports, so it can be tested without rendering and later ported to Go.
- **SOLID**: one responsibility per component or function. Extend through **registries** (a new node, widget, or stack is one new entry, never a scattered `switch`). Keep props small and specific.
- **YAGNI**: no abstraction, config, or feature for a need that does not exist yet. Do NOT build any AI feature until the user asks. The backend is in scope only as far as the user has asked for it (including authentication/session policy, project/catalog storage, code generation, sandboxed runtime, connectors, and dependency provisioning); do not add unrequested backend capabilities.
- **DRY**: one source of truth per concept (model types in one place, one registry file each for nodes, widgets, and stacks, theme tokens in one place).

## 4a. Feature-Based Modular Monolith & Incremental Build Rules

- Workspace stays **one native Go binary with embedded SPA and skills** and one Go module; never introduce microservices, a second runtime port/server, a new package manager, or mandatory Docker/WSL/external cache. Feature-based boundaries are real ownership + dependency rules, not directory churn.
- **Layer ownership** (canonical detailed map: `docs/agent-references/architecture-module-map.md`):
  - Composition: `backend/cmd/*`, `internal/appserver`, `internal/http` composition, frontend `apps/src/app`. Transport: `internal/http` handlers/routes and `internal/mcpserver`; both translate to the same application services (no duplicate business logic, API/MCP schema or auth drift).
  - Features (backend): `sourcefiles`/`workspace` (projects-source), `execbroker` (high-code execution/LSP), `codegen` (low-code codegen), `github` (source control), `projectdeps` (dependencies), `publish`, `skills`, `governance`, `oidc`. Shared contracts (`domain`, `studio` model, `syncstate`, `toolchain`, `dependency`, `buildinfo`) import only shared. Platform (`sandboxd`/`sandbox`, connectors, projectdb, store, config/security/launch, webui, oidcclient) never imports features/transports. Cross-feature imports require an explicit declared edge in `scripts/check-boundaries.mjs`; add an edge only for an intentional public contract.
  - Features (frontend): `features/{auth,projects,ide,studio}` expose explicit public `index.ts` lazy entrypoints; feature code must not import `apps/src/app` or another feature's internals. The only declared feature edge is `studio -> ide` via `@/features/ide`. Shared reused primitives live in `shared/`/`components/ui`; retained pure models live in `domain/`; cross-feature authoritative catalog state lives in `shared/state`.
- **Boundary gate:** `npm run check:boundaries` (and `node scripts/check-boundaries.mjs --self-test`) is mandatory in focused work and full gates. It rejects forbidden backend direction/transport imports, frontend cross-feature deep imports/cycles, feature->app imports, and React/Zustand imports in moved pure domain modules. Do not weaken or bypass it to make a change pass; fix ownership/contracts.
- **Build/dev rules** (details: `docs/development-build.md`):
  - `npm run dev` is loopback-only secure Vite HMR (`localhost:5173`, same-origin proxy to `127.0.0.1:3000` backend watcher). UI-only edits must not run Go build, embed sync, or production bundling; Go edits must not run SPA production build; skills-only edits sync skills without SPA build; test-only edits avoid production builds. Never enable permissive CORS/CSRF/CSP bypass, `allowedHosts: true` default, anonymous tunnels, or dev endpoints in the release binary.
  - `npm run build` is the production pipeline: app-only incremental TS project check (`tsconfig.app.json`), production Vite build, content-aware sync (real-content hash manifest, atomic writes, obsolete cleanup, corrupt/interruption recovery; never unconditional delete/copy), validate SPA+skills embedded, then Go build. Production/default embed (`!mawam_dev`) fails closed when `dist/index.html` is absent; dev uses explicit `-tags mawam_dev` and never embeds placeholder SPA. Never commit `backend/internal/webui/dist` artifacts. Clean checkout dev (`npm --prefix apps ci --workspaces=false` then `npm run dev`/`dev:backend`) must not require a production SPA build; sync canonical skills on initial dev backend start. `npm start` freshness uses complete SPA source/output content fingerprints (deletions/mtimes/corruption) and always runs cached Go build (no incomplete timestamp shortcut); `build:backend` requires existing production SPA and validates/syncs it.
  - `scripts/sync-webui.mjs` compares actual contents, skips all writes on no-op (preserving mtimes), preserves `dist/.keep` if present, rejects symlinks/path escapes/empty SPA, and supports `--spa-only`/`--skills-only`. The dev watcher/build plan share `scripts/lib/backend-inputs.mjs` covering all non-Go `go:embed` inputs (templates, codegen runtime/runtime_tests, sandboxd manifests, toolchain lockfiles, agent_installer); test/testdata/desktop/generated UI outputs are excluded. Native npm commands use `scripts/lib/commands.mjs` (Node + resolved npm CLI JS argv, never direct `npm.cmd` shell shim) and normalized `bin/mawam[.exe]` paths. Status evidence labels distinguish last-verified metadata from presence-only/unverified and must never mark untrusted host PATH presence as supported.
  - `tsconfig.app.json` (production app) and `tsconfig.test.json` (src+test typecheck) are separate native project references under `apps/node_modules/.cache/tsc`; `npm run typecheck` checks both and remains part of owner-authorized full gates. Do not put test files back into the production app project.
  - Keep existing release/build-limit gates: 800-line max, lint `--max-warnings 0`, `npm run build`, boundary check, and owner-authorized `go test ./...`/race/vet/golangci/govulncheck/CI unchanged in policy. Read-only IDE capability/LSP status reads must use cheap last-verified metadata (`DiscoverCapabilitiesStatus`) while full `DiscoverCapabilities` hash/probe checks remain at execution admission.

## 5. Frontend Rules (`apps/`)

- **UI is shadcn/ui only** (style `new-york`) + Tailwind v4 + lucide. Do NOT add another UI kit.
- **General Design System for Generated Frontend / Full-stack Code**: Standalone Design System projects are removed from the wizard; every generated Frontend or Full-stack app auto-generates its UI kit using the **shadcn + Tailwind CSS v4** (`@theme`, OKLCH semantic tokens) ecosystem:
  - **React / Next.js**: `shadcn/ui` (Radix UI / Base UI)
  - **Vue / Nuxt**: `shadcn-vue` (Reka UI)
  - **Svelte / SvelteKit**: `shadcn-svelte` (Bits UI)
- **State is Zustand.** One store per domain; components read the store through selectors.
- **UI language is English only.** No i18n library. The app supports **dark and light** mode.
- **Light/Dark/System Parity (mandatory):** every Workspace UI surface — login and skeletons, Projects, Settings, Studio shells, editors, dialogs, toasts, cards, charts, empty/error states — MUST use semantic theme tokens and render correctly in manual light, manual dark, and system mode (including when the OS preference is the opposite of the manual override). Resolve state through the shared theme provider (`useIsDark`/`ThemeProvider`): apply the `dark` class and `color-scheme`, persist manual overrides in `mawam.theme`, follow OS changes in `system`, and sync the browser-tab favicon to the effective theme. Keep WCAG AA text contrast in both themes; destructive/solid actions use the `destructive-solid` tokens rather than raw `red-*`/`emerald-*` classes with white text. Fixed light-only or dark-only surfaces are prohibited unless listed below as intentional exceptions.
- **Intentional fixed-color exceptions (document, do not “fix”):** dark-only `web/` landing design; video/GLB/timeline media surfaces; `DocumentViewer` PPTX dark slide preview and white PDF pages; generated project templates under `shadcn/*`, WidgetPreview generated `colorMode`/selection chrome, third-party `BrandLogo` marks/tiles, and generated `auth-variant`/`hero-block` templates, which render the project’s own design tokens; modal/sheet overlay backdrops; and semantic status colors. Any new exception must be justified in the PR/issue handoff and kept minimal.
- **Canonical Brand Mark & Favicon:** **Masih Awam Nexus source is the authoritative cross-product brand reference** (`Masih-Awam/Masih-Awam-Nexus` commit `fa9fa0c25d735049eab240f8a9480987ec2f3849`: `web/src/components/BrandMark.tsx`, `web/public/favicon.svg`, `web/src/index.css`; exact paths/hashes recorded in `brand/brand-mark.json`). Never invent or approximate geometry, typography, spacing, border, or palette, and do not use the rejected deployed Workspace favicon as authority. Preserve Nexus's intentional UI-vs-favicon differences: the UI mark uses `--brand-accent` (`fillOpacity` 0.06, `strokeOpacity` 0.45, stroke 1.5, `0...n` at 8.8px/700, `-0.03em`, y 16.5, Plus Jakarta Sans), while the favicon uses distinct light/dark fill/border/text palettes, border opacity, and y 16.6. `brand/favicon.svg` is the exact Nexus source; `scripts/generate-brand.mjs` deterministically derives `brand/favicon-light.svg`, `brand/favicon-dark.svg`, apps/web favicons, and both `BrandMark.tsx` components; run it with `--check` in tests. Keep `brand/appicon.png` and `backend/cmd/mawam-desktop/assets/appicon.png` synchronized, keep the self-hosted Plus Jakarta Sans font assets and licenses, use `--brand-accent`/`--font-brand` theme tokens, and bump the `?v=` favicon cache-buster whenever geometry or colors change.
- `web/` is the landing page and docs. Product code lives in `apps/`, never in `web/`.
- **Native Runtime & OS Sandbox Isolation.** The Workspace runs as a native Go single binary (`cmd/mawam`) serving the embedded `apps/` SPA and API together, paired with an in-process/OS-isolated workload sandbox (`internal/sandboxd`: unprivileged Bubblewrap user namespaces / Linux Landlock, macOS Seatbelt, or the native Windows `windows-restricted` driver using dedicated sandbox accounts, restricted capability tokens, ACLs, Job Objects, and per-account firewall rules with strict-by-default fail-closed admission; no mandatory two-Docker-container topology). On Windows AMD64, native workloads require the one-time elevated `mawam sandbox-setup`; WSL2/Docker/remote remain optional alternatives, never required or silent fallbacks. Untrusted builds, tests, browser checks, renders, and generated runtimes execute under least-privilege filesystem, process, network, credential, and resource isolation; unsupported or missing required controls fail closed rather than silently degrading. The Workspace app never opens a project's database directly: it delegates through the sandbox to separate per-engine connector binaries (`cmd/connector-<engine>`) speaking `internal/connector/protocol`, with toolchains and engines installed on demand inside the sandbox rather than bundled into the app.
- **One port (production); loopback Vite proxy only in development.** `apps/` is built as a static SPA (`npm run build`) and the Go backend serves it together with the API from one origin/port. Development may use the loopback Vite server/proxy (`npm run dev`: localhost:5173 -> 127.0.0.1:3000 with dev issuer set to the dev origin, no CORS/CSRF/CSP weakening, allowlisted hosts only by explicit env opt-in). Never ship a second origin/server or Vite/Node runtime in the released binary.

## 5a. Mandatory Performance, Demand-Driven Loading & Async State Rules

1. **Demand-Driven by Default (`apps/`, `web/`, Generated UI & Backend APIs)**:
   - Code-split and `React.lazy`-load heavyweight routes, editors, panels, dialogs, previews/media, and optional libraries; mount and fetch only when the active view or tab actually needs them.
   - Never issue hidden-tab/offscreen eager fetches, expensive offscreen renders, or speculative installs/builds/credential issuances (e.g., do not mint MCP tokens when opening unrelated Settings tabs).
   - Keep authentication, essential shell/navigation, immediately visible/LCP content (such as above-the-fold hero media with `fetchPriority="high"`), and mandatory safety/authorization prerequisites eager. Document any justified bounded prefetch or critical exception; avoid pointless micro-fragmentation.
   - Use native `loading="lazy"` and `decoding="async"` on below-the-fold/offscreen images and iframes, and never eagerly mount hidden offscreen media layers.
2. **Explicit Async States & Content-Shaped Skeletons**:
   - Every async content surface MUST explicitly handle `idle`, initial `loading`, `success`, `empty`, `error` (with actionable Retry), and `refreshing` states.
   - Use shared shadcn `Skeleton` primitives (`apps/src/components/PageSkeletons.tsx` / `ui/skeleton.tsx`) sized to the actual content layout during initial load (including nested `<Suspense>` boundaries and data fetches).
   - Never leave a blank/stuck screen, indefinite spinner-only or text-only initial content, a loading state masquerading as empty/unavailable/blocked, or a full-page overlay blocking unrelated sections.
   - Keep valid same-key content visible during background/manual refresh, preserve layout/focus/keyboard navigation/scroll/dirty editor buffers, and expose accessible `aria-busy` / `role="status"` and reduced-motion support. Action buttons may show scoped busy/progress state; long-running operations must surface real progress/status and cancellation where supported.
3. **Request Lifecycle, Caching & Visibility-Aware Polling**:
   - Key async requests and caches by authenticated user, project, revision, and active selection; deduplicate in-flight reads, cancel obsolete reads with `AbortController`, and reject stale responses via monotonic sequence/generation guards even when a transport cannot abort.
   - Invalidate cached state on mutations, logout, account switch, and project switch. Use bounded timeouts, retry/backoff, and avoid overlapping polls or sequential network waterfalls.
   - Pause nonessential background polling when `document.hidden` (`Page Visibility API`) or inactive, and resume cleanly when visible. Keep required SSE, auth, and active-operation tracking correct; never cancel committed writes simply because a view unmounts.
4. **Backend API Performance (`backend/`)**:
   - Separate bounded summary reads from heavy detail reads, paginate collections, and defer expensive local tree/bundle/audit/diff work until binding, connection, and fail-closed authorization checks pass.
   - Propagate `context.Context` cancellation and deadlines across handlers and provider calls; never bypass security checks, persist partial/corrupt data, or weaken mandatory verification.
5. **Verification & Release-Gate Enforcement**:
   - Maintain a per-surface inventory covering routes, dialogs, tabs, editors, lists, media, and async endpoints with demand triggers, loading/error/refresh handling, request counts, and test evidence.
   - Include focused Vitest/store/API and real headless Chromium regressions verifying: initial navigation excludes inactive feature requests/chunks, selecting a feature shows a local skeleton under delayed network and transitions to ready, errors offer working retry, refresh preserves valid content, rapid project/account/tab switches cancel stale responses, and hidden documents pause nonessential polling.
   - Record reproducible before/after browser network request and chunk measurements on representative Low-Code, High-Code, and GitHub flows alongside the 800-line and existing quality gates.

## 6. Backend Rules (`backend/`)

- Go + Fiber + GORM, database-agnostic (no driver-specific SQL outside `internal/store/db.go`). SQLite is the default and must run with the WAL journal.
- Clean Architecture again: `domain` and `oidc` know nothing about Fiber or GORM; `store` and `http` plug in at the edges.
- The Workspace app authenticates with one `HttpOnly` session cookie and never holds a token: no tokens in JavaScript, `localStorage` or `sessionStorage`. Every state-changing `/api` route uses the `sameOriginJSON` guard (JSON only, same origin).
- Browser storage is being emptied step by step, login first. Auth uses HttpOnly cookies and keeps no tokens there. A project's database password is write-only: it lives encrypted in the sandbox and the Data tab reads real rows. Projects live in the Go backend via `/api/v1/projects`; remaining browser storage is limited to UI-only preferences such as `mawam.theme`, panel sizes, and local reload/sign-out markers. Do not put new authoritative app data in browser storage, and never add credentials or tokens to it.
- Other apps use this server as SSO through OIDC authorization code + PKCE (S256 only). There is **no registration**: accounts are provisioned, and the default administrator is documented in `backend/README.md`.
- A connector is a separate program (`cmd/connector-<engine>`) that speaks `internal/connector/protocol` and sees only its two limits; the sandbox installs, updates and runs it. Never let the browser or the app run a connector or open a project database directly.
- Anything that changes a database must build its SQL on the server from the table model (never accept SQL from the browser), quote every identifier, check every default value against its column type, run in one transaction, show a preview the user confirms first (with explicit confirmation for destructive drops), and record every 1-Click Publish in the Migration Journal with rollback SQL.
- Extra Go gates (run only when the owner explicitly requests full local verification or inside the owner-authorized manual CI; never automatically during development, not mandatory pre-merge, and no coverage percentage gate), all clean: `gofmt -l .` (no output), `go vet ./...`, `golangci-lint run`, `govulncheck ./...`, `go test -race ./...`. Owner-authorized unified CI runs these and the frontend/DB/E2E checks on GitHub-hosted runners, gating automatic release publication; agents do not dispatch or rerun CI without explicit owner request.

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

## 9. Direct Frontend / Full-stack Workflow (No Separate UI/UX Mode)

- **UI/UX prototype creation is retired**: new projects start directly as **Frontend**, **Full-stack**, **Backend**, or **Database** (legacy `kind: "uiux"` types remain only for safe backward-compatible deserialization).
- **Preview Isolation**: `/api/v1/runtime/*` (and the runtime proxy) uses `runtimeCSP` while `spaCSP` keeps `script-src 'self'`.

## 10. Documentation Style & Visual System

**Permanent rule — human docs are visual-first, short, and scannable; agent docs hold the deep contracts.** `AGENTS.md` is the canonical operational rulebook for coding agents; `skills/**` holds task-specific agent playbooks; [`docs/agent-references/`](docs/agent-references/README.md) holds exhaustive engineering contracts, inventories, parity matrices, and evidence archives. Keep one canonical source per fact.

| Surface | Audience | Required presentation |
| --- | --- | --- |
| `README.md` | New users | Concise product showcase (~250–400 prose words), live screenshots, truthful download links, custom overview SVG, compact nav |
| `CONTRIBUTING.md` / `backend/README.md` | Human contributors | Custom SVG pipeline/topology, compact role/entry tables, copyable commands; link deep rules to `AGENTS.md` & `docs/agent-references/` |
| `docs/*.md` | Humans using or maintaining Workspace | Short prose, bespoke custom SVGs for diagrams, real current screenshots for UI, compact key-point tables |
| `AGENTS.md` / `docs/agent-references/**` | Coding agents | Complete contracts, invariants, tool/resource inventories, parity matrices, deferred ledgers, historical evidence |
| `skills/**` | Agents using Workspace | Task-specific playbooks referencing canonical policy (do not rewrite solely for human visual polish) |

- **Custom SVG for human diagrams (mandatory):** design bespoke, self-contained, editable SVGs under `docs/assets/` (no Mermaid exports or generic recycled card templates). Use explicit `viewBox`, `<title>`/`<desc>`, system typography, light/dark `@media (prefers-color-scheme: dark)` contrast, short 1–5 word labels, and zero external fonts, scripts, tracking, or embedded rasters. Mermaid may remain in agent-specific references (`docs/agent-references/**`).
- **Real screenshots for UI:** capture current UI from running `web/` and `apps/` rather than mockups or superseded assets. Crop cleanly and avoid secrets. Whenever a documented surface differs by theme, ship a matched light/dark pair captured from the same view/state (including `hero-workspace-light/dark`), and select the matching asset with `<picture>`/`prefers-color-scheme` in README and docs; custom SVG illustrations must likewise provide `@media (prefers-color-scheme: dark)` colors. Re-capture affected screenshots whenever theme tokens, layout, or brand assets change.
- **Restraint & accuracy:** short, direct sentences; no filler, repeated introductions, AI marketing clichés, prose stuffed into table cells, or unnecessary em dashes. Verify routes, asset availability, and commands against actual source/release metadata. Keep copyable commands in selectable Markdown.
- **Mandatory visual review:** render-verify affected human docs and SVGs across desktop (`1280–1440px`), tablet (`~768px`), and mobile (`375–430px`) in light and dark themes (checking overflow, broken images, contrast, clipping, and legibility). Also validate XML accessibility, relative links/anchors, and `git diff --check`. Do not add arbitrary word-count CI gates or unnecessary CI runs for docs-only changes.

## 11. UI Copy & Default Language

- **Default app language is English (`en`)**: all Workspace UI copy in `apps/src/` and `backend/` (labels, buttons, placeholders, tooltips, empty states, status banners, and error messages) MUST be written in clear, natural English — never Indonesian — regardless of the language used in conversation with the user.

## 12. Release Contract, Cross-Platform Desktop & Anti-Hallucination Rules

### Canonical AMD64 Release Asset Naming (6 Assets + `checksums.txt`)

Every new release MUST clearly distinguish **Desktop App (GUI + bundled CLI)** from **Standalone CLI (headless/terminal)** in the filename itself:

| Platform | Desktop App (GUI + bundled CLI) | Standalone CLI (headless/terminal) |
| --- | --- | --- |
| **Windows x64** | `mawam-desktop-windows-amd64-setup.exe` | `mawam-cli-windows-amd64.exe` |
| **Linux x64** | `mawam-desktop-linux-amd64.AppImage` | `mawam-cli-linux-amd64` |
| **Intel macOS x64** | `mawam-desktop-macos-amd64.dmg` | `mawam-cli-macos-amd64` |

- `checksums.txt` MUST list exact SHA-256 digests for all 6 assets (sorted by filename).
- Legacy `v0.1.0` CLI-only asset names (`mawam_darwin_amd64`, `mawam_linux_amd64`, `mawam_windows_amd64.exe`) are retained **only** in `LEGACY_CLI_ASSETS` (`scripts/release/publish.mjs`) to verify the immutable historical `v0.1.0` release. Never emit them for new releases.
- Single sources of truth: `scripts/release/publish.mjs` (`RAW_CLI_ASSETS`, `DESKTOP_ASSETS`, `EXPECTED_ASSETS`), `scripts/release/version.mjs` (`renderReleaseNotes`), `scripts/desktop/{linux,windows,darwin}.mjs`, `cli/bin/install.mjs` (`releaseAssetName`), `web/src/data/site.ts` (`DOWNLOAD_PLATFORMS`), and `.github/workflows/ci.yml`. Always keep all of them in sync.

### Release Description & Version Discipline

- Every GitHub release body generated by `renderReleaseNotes` (`scripts/release/version.mjs`) MUST include:
  1. Clear **Which file should I download?** guidance distinguishing **Desktop App (`mawam-desktop-*`)** (GUI + bundled CLI) vs **Standalone CLI (`mawam-cli-*`)** (headless/terminal/CI).
  2. **Downloads & SHA-256 Checksums** table (`Platform | Type | Asset | SHA-256`).
  3. Copyable per-OS **Verify & Install** snippets (Linux `sha256sum -c`, macOS `shasum -a 256 -c`, Windows `Get-FileHash -Algorithm SHA256`).
  4. **Platform Notes & Requirements** (GTK3/WebKitGTK 4.1 + FUSE fallback, WebView2 Evergreen, one-time `mawam sandbox-setup` for native OS-isolated managed workloads on Windows AMD64 with WSL2 optional, Intel macOS 12+, unsigned SmartScreen/Gatekeeper notice, no ARM64 yet).
  5. Hidden provenance marker `<!-- mawam-release run=<id> revision=<sha> -->` and the phrase `"native Wails v3 desktop packages"`.
- **No accidental version bumps**: `resolve-version.mjs` auto-increments the patch version on every fresh `main` CI dispatch. When updating an existing release's names or notes in-place without bumping the version, **do NOT dispatch `main` CI**; instead verify digests, rename/upload/delete/edit on the existing tag via `gh release`.

### Mandatory Grounding Before Editing (No Blind CI Trial-and-Error)

- **Always inspect pinned dependency source and official docs BEFORE editing** native WebView, sandbox, packaging, or CI workflow code (e.g., cached Wails `v3@v3.2.0` under Go module cache). Never guess method names, COM vtable indices, delegate behavior, or runner flags.
- **Verify locally first**: run `node scripts/check-max-lines.mjs`, targeted `node --test cli/test/*.test.mjs`, `web` tests/lint/build, and Go `vet`/`build` (including `GOOS=windows GOARCH=amd64 CGO_ENABLED=0`) before pushing or triggering CI.
- **Never blindly retry unchanged failures**: inspect full failed job/step logs first; only rerun `--failed` for proven transient GitHub runner infrastructure errors (e.g., `ENOTFOUND` during `actions/download-artifact` or runner queue cancellation with empty `steps: []`).

### Verified Cross-Platform Invariants (Do Not Regress)

- **Windows native sandbox (`windows-restricted`)**:
  - Readiness/doctor must fail closed with `setupCommand: "mawam sandbox-setup"` when the protected marker, dedicated offline/local/online accounts, DPAPI credentials, per-account firewall rules, or persistent WFP loopback filters cannot be verified; never advertise capability from a basic/degraded driver and never fall back to an unisolated launch. Setup requires a same-account administrator UAC consent prompt; cross-account administrator credentials are rejected before state mutation because credentials remain user-scoped DPAPI-protected, and the non-elevated launcher bounds child wait/exit verification and re-verifies readiness under the original non-elevated user.
  - Workloads run as a dedicated sandbox account via `CreateProcessWithLogonW`, then a restricted capability token (`DISABLE_MAX_PRIVILEGE` + `LUA_TOKEN`) inside a Job Object created suspended before `AssignProcessToJobObject`/`ResumeThread`; per-workload capability SIDs gate writable roots while a shared read capability SID gates toolchains. Keep the 800-line limit (split config/capabilities modules as needed).
  - `mawam sandbox-setup` is the only elevated path; it provisions local standard accounts, password DPAPI protection, hidden sign-in entries, SID-scoped Windows Firewall rules, and persistent WFP loopback-block filters for offline/local roles, then re-verifies them. WFP filter security descriptors grant administrators full control and authenticated users read-only access so non-elevated readiness checks verify filters via `FwpmFilterGetByKey0`; never execute untrusted workloads elevated or silently relax firewall/global security settings.
  - Use platform helpers (`nodeToolInvocation`, `nodeStackBinary`, `platformSymlink` junction replacement, `platformRuntimeEnv`, `lspFileURI`) rather than POSIX paths or `.cmd` shell shims; `go test` native Windows isolation (not only cross-compilation) before claiming parity.
- **Windows WebView2 (pinned Wails `v3@v3.2.0`)**:
  - Use direct `(*edge.Chromium).Eval(script)` inside `application.InvokeSync` — **NOT** `window.ExecJS(...)`, which silently buffers into `w.pendingJS` whenever `w.runtimeLoaded == false`.
  - Verify the main-frame URL synchronously via `ICoreWebView2::GetSource()` — **NOT** `Chromium.EvalWithResult`, whose `scriptCompletion` embeds `*Chromium` (`QueryInterface` returns `S_OK` without writing `*ppv`, dropping callbacks).
  - Under Wails's wildcard `COREWEBVIEW2_WEB_RESOURCE_CONTEXT_ALL` filter, check `ICoreWebView2WebResourceRequestedEventArgs::GetResourceContext` (vtable index `7`, fail-closed defaulting to document) so only document requests receive synthetic HTTP `204`.
  - NSIS 3 installers (`mawam-desktop-windows-amd64-setup.exe`) use a PE32 x86 (`0x014c`) stub while installed `mawam-desktop.exe` and `mawam.exe` are AMD64 (`0x8664`); pass `_?=<installDir>` when invoking `uninstall.exe` synchronously in tests.
- **macOS `WKWebView` (pinned Wails `v3@v3.2.0`)**:
  - Wails's `WebviewWindowDelegate` does not implement `decidePolicy` or `createWebViewWithConfiguration` selectors, so `WKWebView` caches `respondsToSelector: == NO`. After `class_replaceMethod` in `security_darwin.m`, **always** retain both weak delegates, set them to `nil`, re-assign them, and release them so WebKit refreshes cached selector flags and blocks server 302 redirects.
  - Keep `backend/internal/sandboxd/toolchains_video.go` at or under 800 physical lines.
