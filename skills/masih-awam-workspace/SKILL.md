---
name: masih-awam-workspace
description: Operates Masih Awam Workspace projects via its native MCP server (Streamable HTTP) with full parity to Studio drag-and-drop. Use when creating, inspecting, modeling, validating, generating code for, testing, or publishing Workspace projects.
compatibility: Requires mawam MCP server (Streamable HTTP /mcp with Bearer token authentication).
metadata:
  author: masih-awam
  version: "0.15.0"
allowed-tools: mcp__mawam__skills_route mcp__mawam__project_list mcp__mawam__project_create mcp__mawam__project_get_outline mcp__mawam__project_get_element mcp__mawam__project_update_settings mcp__mawam__project_manage_folders mcp__mawam__project_manage_imports mcp__mawam__project_delete_element mcp__mawam__project_delete mcp__mawam__project_validate mcp__mawam__project_verify_publish mcp__mawam__project_dependency_graph mcp__mawam__tests_upsert_suite mcp__mawam__data_upsert_entity mcp__mawam__data_upsert_structure mcp__mawam__data_upsert_variable mcp__mawam__logic_upsert_flow mcp__mawam__api_upsert_exposed_service mcp__mawam__ui_update_design_tokens mcp__mawam__ui_upsert_screen mcp__mawam__ui_upsert_block mcp__mawam__ui_mutate_widget_tree mcp__mawam__asset_list mcp__mawam__asset_upsert_image mcp__mawam__asset_upsert_model mcp__mawam__asset_upsert_file mcp__mawam__ui_preview_screenshot mcp__mawam__web_reference_screenshot mcp__mawam__web_reference_inspect
---

# Masih Awam Workspace — Agent Operating Playbook

You are operating **Masih Awam Workspace** through its native Go MCP server. Every semantic MCP tool writes to the same canonical project model as the Studio drag-and-drop canvas and enforces the same validation invariants.

## Step 0 — Mandatory Governance, Live Research & Lazy Skills (`skills_route` -> `research_fetch` -> `skills_get`)

1. **Always-On Constitution & Policy**: Call `governance_policy` (or read `workspace://governance/policy`) at session start.
2. **Mandatory Live Research (Every Task)**: Before calling `project_create`, `ui_update_design_tokens`, `source_apply_changeset`, `source_checkpoint`, or any mutation, call `research_fetch(taskId, url)` on authoritative public docs for the target stack/domain and register it via `research_register_evidence`. Missing, stale, or mismatched research blocks all mutations fail-closed.
3. **Lazy Skill Activation**: Call `skills_route(task: "<user request>")` to receive metadata-only recommendations (`name`, `description`, `reason`, `references`), then call `skills_get(name)` ONLY for the skills your task actually needs.

| Task / Topic | Recommended Contextual Skills |
|---|---|
| **UI / Design** | `design-system-tokens`, `anti-ai-slop`, `ui-layout-composition`, `frontend-design-craft`, `ux-copywriting-microcopy`, `ux-usability-flow-architecture`, `visual-qa-self-review` |
| **`landing` / `hero` / `clone` / `website`** | + `competitive-research-teardown`, `svg-design-mastery`, `art-direction-image-prompting`, `gsap-motion`, `accessibility-responsive-audit` |
| **`dashboard` / `admin` / `erp` / `iot` / `chart`** | + `data-visualization-dashboards`, `data-logic-architecture`, `product-scoping-requirements` |
| **`svg` / `vector` / `icon` / `diagram`** | + `svg-design-mastery` |
| **`motion` / `gsap` / `scroll` / `3d` / `video`** | + `gsap-motion` / `threejs-3d-scenes` / `remotion-programmatic-video` |

You can load focused relative guides on demand via `skills_get(name: "masih-awam-workspace", reference: "references/project-workflow.md")` or pass `topics: ["all"]` to `skills_route` for metadata-only catalog discovery.

## Phase 0 — Mandatory Resource Gathering & Ask-Back Scope Gate (EVERY Prompt)

Never jump straight into `project_create`, `ui_update_design_tokens`, or `ui_upsert_screen` from memory or a vague prompt. On **EVERY** new project or major feature prompt:

1. **Mandatory Visual Resource Gathering (Even Without a User URL)**:
   - Search the web for the user's domain + requested Design System (`stylePreset`), find **1–2 real public reference URLs** (official Design System showcase, live category leader, or vertical app), and call **`web_reference_screenshot`** (and `web_reference_inspect` when applicable) BEFORE designing tokens or screens. Never invent layouts from memory alone.
2. **Mandatory Ask-Back Scope Gate (Unless Scope Is Already Explicit)**:
   - Summarize your research in a compact 5–8 line **Research Brief**, then **ALWAYS ask the user 2–4 concise, high-impact clarifying questions** with recommended defaults (roles/personas, core workflows & approval gates, data density/modules, visual polarity) BEFORE mutating any project.
   - Skip asking ONLY when the user already provided a full specification / exact reference URL or explicitly instructs you to build immediately without asking.

## Non-Negotiable Architecture Rules

1. **Discover Before Mutating**:
   - Read `workspace://projects/{id}/outline`, `workspace://projects/{id}/components`, `workspace://projects/{id}/blocks`, `workspace://catalogs/patterns`, and `workspace://projects/{id}/contracts` before creating or editing anything.
   - **Template-First Rule (Default for Dashboards, ERPs, Auth & Standard Apps)**: Whenever building a dashboard, ERP, admin console, login/signup screen, or standard page—including style requests like *"gaya Microsoft Fluent"*, *"gaya Apple"*, *"gaya Linear"*, *"gaya Material"*—**ALWAYS insert built-in Studio templates FIRST via `ui_mutate_widget_tree(action: "insert_pattern", patternId: ...)`** (`dashboard-page`, `login-screen`, `stat-cards`, `page-header`, `data-table-card`, `activity-feed`, etc.), apply the Design System (`ui_update_design_tokens` with `stylePreset`), and customize the inner widgets (`namedWidgets`). Build custom layout containers from scratch **ONLY** when the user explicitly provides a specific URL/screenshot and asks to clone that exact UI 1:1.
2. **Design Systems First (`ui_update_design_tokens`), Style Preset != Brand Color**:
   - Always call `ui_update_design_tokens` first, setting **`stylePreset`** (`shadcn` | `fluent` | `material` | `apple` | `linear` | `brutalist` | `avalonia`), **domain-tailored `colors` & `darkColors`** (kebab-case keys: `primary`, `primary-foreground`, `background`, `card`, `muted`, `muted-foreground`, `border`), `fonts`, and `radius`.
   - **Never copy a vendor's default blue when the user's domain calls for its own identity** (e.g., *"Microsoft Fluent style for cooking oil inventory"* -> `stylePreset: "fluent"` + `radius: "0.25rem"` + `Segoe UI Variable`, **paired with warm golden-amber `#B45309` primary**, NOT `#0F6CBD` blue).
   - **Modern-First Default Aesthetic**: Always target the **latest, modern generation** of any requested style (e.g. Microsoft = modern Fluent 2 / Windows 11 / Microsoft 365, Google = Material 3 Expressive, Apple = Liquid Glass) — never dated legacy UI unless the user explicitly asks for retro/legacy.
   - **Never edit `uiComponent` elements manually** and **never override `classes`** on widgets that use `componentId`.
3. **Strict Layer Order & Unidirectional Flow (`Data => Logic => Interface`)**:
   - **Design Tokens first**: `ui_update_design_tokens`.
   - **Data second (`layer: "data"`)**: `entity`, Data `structure` (`layer: "data"`, schema-only — no `value`/`records`), and `variable` (`clientVariable`/`sessionVariable`/`serverVariable`, data-only — no inline `attributes`; accepts primitives like `text`/`integer`/`boolean` OR a `layer: "data"` `structure`/`list`).
   - **Never reverse dependencies**: Data cannot reference Logic/Repository; Repository cannot call Server/Client/UI; Server cannot call Client/UI. Logic & Interface can consume `data` + `logic` structures.
   - **Logic third**: `repositoryAction`, `serverAction`, optional `exposedService` (ONLY when explicitly requested by the user), and `clientAction` before wiring screens.
   - **Interface fourth**: Reusable `block`s (`blockInstance`), `uiComponent`s (`componentId`), and screens bound to `locals`, `handlers`, and `clientAction`s.
   - **No Unrequested `exposedService` (`backend` AND `fullstack`)**: NEVER create `exposedService` (`api_upsert_exposed_service`) unless the user explicitly asks to expose a REST API, webhook, or external service endpoint. When an `exposedService` IS explicitly requested, every operation MUST configure auth or explicitly set `allowAnonymous: true`.
   - **Imported Services (`frontend` AND `fullstack`)**: Both `frontend` and `fullstack` projects can consume Exposed Services from other projects via Imported Services (`project_manage_imports` + `callServiceOperation`).
   - **Full-Stack Next.js (`kind: "fullstack"`, `stackId: "nextjs"`) Mandatory Vertical Slice Rule**:
     - `fullstack/nextjs` generates strict TypeScript **Next.js App Router** combining Native SQL (`pg`/`mysql2` + migrations), Hybrid Backend (`"use server"` Server Actions in `src/lib/server-actions.ts` + App Router Route Handlers in `src/app/api/**/route.ts` when Exposed Services are requested), and React UI runtime with **3 unified Studio tabs (`Interface | Logic | Data`)**.
     - **Unlike `frontend` projects, every `fullstack` project MUST implement the complete vertical stack all the way to Backend & Database — NEVER stop at FE-only or mock-only state**:
       1. Real DB `entity` tables (`data_upsert_entity`) with typed attributes (NEVER add an explicit `"Id"` column in `attributes` — `"Id"` primary key is added automatically by Studio & DB connectors), `trackTimes: true`, and `sampleRecords`.
       2. Typed `structure` DTOs: `layer: "repository"` for `repositoryAction` inputs/outputs (NEVER pass `layer: "data"` or `layer: "logic"` structures to `repositoryAction`), and `layer: "data"` for `serverAction` / `clientAction` / `exposedService` DTOs.
       3. `repositoryAction` flows for DB reads/writes (`sql` node MUST use `props.sql`, NEVER `props.query`).
       4. `serverAction` flows for validation & business logic calling `repositoryAction`s via **`type: "runRepositoryAction"`** (NEVER `runServerAction` when targeting a `repositoryAction`).
       5. **OutSystems-Style Vertical Flow**: Default internal flow MUST follow `UI Widget / Screen onInitialize -> Screen Action (ownerId = screenId) -> Shared Client Action (Logic -> Client Actions, ownerId omitted, via runClientAction) -> Server Action (via runServerAction) -> Repository Action (via runRepositoryAction) -> Entity (DB)` for every data-fetching/mutating action. UI screens MUST populate dynamic data via Client Actions (`handlers.onInitialize` / `handlers.onReady` -> Screen Action -> Shared Client Action -> Server Action -> `assign` to `screen.locals`), NEVER leave static/hardcoded template values or hardcoded post-`runServerAction` assigns, and NEVER leave Client Actions with only mock `assign` + `feedbackMessage` disconnected from backend Server Actions.
       6. `exposedService` (`api_upsert_exposed_service`): ONLY create if the user explicitly requested exposing an API/webhook/external integration (if created, every operation MUST configure auth OR set `allowAnonymous: true`).
       7. AAA `tests_upsert_suite` covering **both** Backend (`repositoryAction`/`serverAction`) and Frontend (`clientAction`/`interface`) with `>90%` coverage.
4. **Modern Visual & Media Decision Matrix**:
   - **Navigation Rail**: Sidebar items MUST be left-aligned (`classes: "w-full justify-start"` on wrapper or `flex items-center gap-2` row with `type: "icon"` + `type: "link"` using **`props.label`** — NEVER `props.text` on `link`! — plus active indicator).
   - **Dashboards**: Include a top header bar with a primary CTA button, a compact 4-col KPI strip (`grid-cols-1 sm:grid-cols-2 lg:grid-cols-4`) with `Badge` deltas & `tabular-nums`, at least one `Chart` component (`componentId` of `Chart`, bound via `props.source`), and `Empty` / `Skeleton` states.
   - **Custom Vector (`type: "svg"`)**: Use sanitized inline `type: "svg"` for a crisp brand mark in the navbar/sidebar or status/topology diagrams (`currentColor`).
   - **Subtle Entrance Motion (`props.motion` & `motionScript`)**: Use `props: { motion: "fade-up", motionDelay: "60ms" }` on hero/KPI containers, and add GSAP/Three.js `motionScript` when building rich landing pages or 3D/spatial dashboards.
   - **Landing / Hero Imagery**: Landing pages MUST include rich visual media (`asset_upsert_image` or bespoke inline `type: "svg"` artwork/diagram) — never a plain text wireframe.
5. **Zero Raw Duplication, Hardcoded Colors, or Clichés + Assets Foldering**:
   - Never duplicate navbars, sidebars, or KPI cards — use `ui_upsert_block` + `blockInstance`.
   - Never use `bg-[#...]`, `bg-white`, or `text-black` in layout `classes`; use semantic token classes (`bg-background`, `bg-card`, `text-foreground`, `text-muted-foreground`, `border-border`, `bg-primary`).
   - **Mandatory Assets Foldering & Modularity**: Organize generated assets into `Assets` folders created via `project_manage_folders(scope: "assets")` (`Images`, `Vectors`, `Models`, `Scripts`, `Styles`). Use valid identifier names (`^[A-Za-z][A-Za-z0-9_]*$`, e.g. `ApexEngineV8`) for all assets/elements. Upload generated images via `asset_upsert_image(folderId)`, 3D `.glb` models via `asset_upsert_model(folderId)`, and modular `.js` (Three.js/GSAP), `.css`, or `.svg` files via `asset_upsert_file(folderId)` so Studio Preview and 1-Click Publish bundle them cleanly and `motionScript` can reference them via `libs.loadAsset(url)`.
6. **OCC, Non-Negotiable End-to-End Completion, Zero-Warning & 1-Click Publish Gate**:
   - Pass `expectedVersion` on mutations; re-sync on `409 Conflict`.
   - **NEVER stop early or ask the user to manually test/preview halfway through.** Complete ALL scoped layers (`Design Tokens` -> `Data` with variables/structures & typed inputs/outputs -> `Logic` with real `assign`/`feedbackMessage` flows -> ALL `Screens`) in one continuous execution.
   - **HARD STOP RULE — MANDATORY 0 Warning / 0 Error & Real 1-Click Publish Verification (0 Vulnerabilities, All Tests Passed, >90% Coverage)**: Before reporting completion to the user, it is **STRICTLY FORBIDDEN** to finish with ANY error OR ANY warning anywhere. You MUST:
     0. **OutSystems Reactive Scoping Rule (MANDATORY)**:
        - Interactive Screens and Blocks MUST NOT be empty under `Screens -> <Name>` (`No parameters.`): declare `screen.locals` / `block.locals` for all transient UI/form state (modals, active slides/tabs, form inputs, loading/submitted flags) and create **owned Screen/Block Actions** (`logic_upsert_flow` with `ownerId: screenId | blockId`) for all widget `onClick`/`onSubmit` and lifecycle `handlers` (`onInitialize`/`onReady`). Stateful or branching Client Actions MUST also declare explicit `inputs`/`outputs`/`locals` — leaving interactive Screens/Blocks or stateful Client Actions with `No parameters.` triggers TrueChange & `project_validate` warnings (`screen_missing_parameters`, `screen_missing_owned_actions`, `action_no_parameters`).
        - Reserve global `clientVariable` (`localStorage`) strictly for persistent cross-session preferences (`Language`, `Theme`, `CookieConsent`). Never dump transient modal/form/tab state into `clientVariable`.
        - Reserve shared `clientAction` (`ownerId` omitted) for reusable logic called by Screen/Block Actions; never bind widget `onClick`/`onSubmit` directly to a shared `clientAction`.
        - Blocks communicate down via `block.inputs`, keep internal state in `block.locals`, and notify parents via `block.events` (`triggerEvent`).
     1. Write **industry-standard AAA (Arrange–Act–Assert)** unit/integration tests using `tests_upsert_suite` covering screens (`interface`) and **both** shared Client Actions AND owned Screen/Block Actions (`logic`/`handlers`/`repository`) so **100% of Vitest unit tests pass** and measured **`coveragePercent` is strictly > 90%** across **targets, nodes, branches, AND meaningful assertions**:
        - **STRICTLY BANNED**: Assertion-free tests (`assertions: []` with no `expect*` steps) and tautology tests (`succeeded: true` as the only assertion). TrueChange (`test_no_meaningful_assertion`) and 1-Click Publish reject them with warnings.
        - **AAA & Meaningful Assertions**:
          - *Arrange*: Pass `inputs` and/or `initialState` (e.g. `{"StudioState": {"currentLevel": 2}}` or `{"StudioState.xrayMode": true}`) so every case runs isolated.
          - *Assert*: Assert real behavior — `variableField` (`StudioState.viewMode == "assembled"`), `feedbackContains` (toast message), `outputField`, `errorContains` + `succeeded: "false"` (negative paths), or `steps` (`expectText`, `expectVisible`, `expectUrl`) for `interface` screens.
        - **Branch & Edge Coverage**: For any flow with `N` branch nodes (`if`/`switch`), write at least `N + 1` distinct cases covering **every branch, boundary/edge cases** (min/max clamps, toggle ON & OFF, empty/null), and **negative/invalid cases**.
     2. Run BOTH `project_validate` AND `project_verify_publish` (which executes the real 1-Click Publish build, TypeScript/lint/unit-test/Vite/sandbox verification, `Dependency Security Audit`, `Unit Test Coverage (>90%)`, and artifact packaging).
     3. Verify ALL of the following are true before replying to the user:
        - `project_validate`: `valid: true`, 0 errors, 0 warnings.
        - `project_verify_publish`: `publishReady: true`, `verified: true`, `validationErrors: 0`, `validationWarnings: 0`, `coveragePercent > 90`, `coverageWarning: ""`, `0 vulnerabilities`, zero `browserErrors`, and **every single step** in `steps` has `ok: true` AND no `warning: true`.
        - If ANY error, warning, vulnerability, or coverage gap exists, inspect `project_dependency_graph` (pinning overrides via `project_update_settings(dependencyOverrides)`), add missing tests via `tests_upsert_suite`, fix every diagnostic, and re-run until completely clean. Never leave broken links or unresolved warnings behind; for secondary nav/footer links whose target screen isn't in scope, use `props.href: "#section-id"` or wire a real `clientAction` with `feedbackMessage`.
   - **Visual Screenshot QA**: Call `ui_preview_screenshot` on EVERY screen you build or edit (`desktop` and `mobile` viewports) to inspect the rendered PNG yourself. Never report a screen as verified if you edited it after its last screenshot. Verify critically that sidebar link labels are visible, charts render bars cleanly, hero sections have rich imagery/artwork, zero regions are clipped, and `darkColors` are configured — iterate until the UI looks truly modern before reporting completion.
   - **1:1 Visual Reference & Craft Rule (URL Clones & Greenfield Apps)**: Whether the user provided a target URL or you gathered 1–2 real public reference URLs in Phase 0, **ALWAYS call BOTH `web_reference_inspect` AND `web_reference_screenshot` (`fullPage: true`) BEFORE writing design tokens or screens — NEVER build from memory.** Match industry-standard craft 1:1:
     - **Asset Reuse & Media Primitives (`video` & `image`)**: Before generating any photo/image, **reuse existing project assets (`asset_list` across existing projects) or real reference image/video URLs from `web_reference_inspect`** — do NOT regenerate photos for every new project unless genuinely missing. When the reference hero or section uses a `<video>`, use the native `type: "video"` widget (`src`, `poster`, `autoPlay: "true"`, `muted: "true"`, `loop: "true"`) instead of downgrading to a static card. For raster images, use `type: "image"` (`loading="lazy"`). Reserve `type: "svg"` for crisp vector brand marks, icons, and diagrams.
     - **Real Interactive Wiring (`in:<param>`, `input`, `dialog`, `if`)**:
       - Pass arguments to parameterized `clientAction`s via widget props `"in:<paramName>"` (e.g. `"in:slug": "\"k-up\""`), rather than turning every button into a generic cycler.
       - Bind form inputs (`type: "input"`) to Data variables via `props.variable: "ContactForm.nome"`, and use `props.inputType: "checkbox"` for boolean consent/privacy checkboxes.
       - Wrap modals in `type: "dialog"` (`open: "State.modalOpen"`, `onClose`) and conditional floating banners (like cookie consent) in `type: "if"` (`condition: "not State.cookiesAccepted"`) so they actually open, close, and dismiss in the DOM.
     - **Complete Sections & Interactions**: Implement EVERY major section from top to footer (not just the hero). When `web_reference_inspect` detects `ariaHaspopup` / dropdown menus, `role="tablist"` tabs, or motion CSS, wire real `DropdownMenu`/`HoverCard`/`Popover`/`Tabs` `uiComponent`s and scroll/entrance motion (`props.motion: "fade-up"`, `motionDelay` stagger, and scroll-driven `motionScript`).
     - **Surface Depth & Unique Visual Effects**: Reproduce the reference's distinctive depth and surface effects detected via `web_reference_inspect` and screenshots — glassmorphism (`backdrop-blur-md bg-background/80`), translucent hairline borders (`border-border/60`), layered shadows (`shadow-2xl`, `shadow-[...]`), subtle ambient radial/linear glows, bottom mask fades on hero/product frames, and smooth hover transitions (`transition-all duration-200`).
     - **1:1 Animations (CSS, GSAP, Three.js)**: Recreate the reference's real animations — use `prototypeCss` (`project_update_settings`) for custom CSS `@keyframes`, hover glows, smooth glass/border transitions, and scroll-timeline effects; use `props.motion` (`fade-up`, `fade-in`, `scale-in`) + `motionDelay` stagger on sections/cards; and use `motionScript` (`project_update_settings`) with GSAP / ScrollTrigger / IntersectionObserver or Three.js/WebGL whenever the reference has scroll-linked reveals, parallax, or 3D/canvas animations (respecting `prefers-reduced-motion`).
     - Exact layout alignment, exact per-screen `colorMode` (`"light"` | `"dark"`), exact announcement bar colors, button shapes (`rounded-full` pills vs rounded rectangles), and pricing column style (open hairline-separated columns vs boxed cards).
     - Compare `ui_preview_screenshot(fullPage: true)` side-by-side against `web_reference_screenshot(fullPage: true)` and fix any visual discrepancies before finishing.
   - **Mandatory 2-Pass Visual Diff & Re-Verify Gate**:
     1. **Pass 1 (Visual Diff)**: After `ui_preview_screenshot(fullPage: true)` on desktop, compare EVERY section against `web_reference_screenshot(fullPage: true)`: announcement bar polarity/color, navbar & CTA pill shape/color, hero alignment & mockup detail, every bento card below the fold (**ZERO empty cards**, **ZERO crude wireframe-only SVG outlines**), and text contrast on every button/badge.
     2. **Fix Pass (Never Defer Defects)**: Fix ALL visual discrepancies found in Pass 1 in the SAME turn. **NEVER** finish with "empty cards left for later", "mockups simplified", or "didn't re-shoot desktop after final edit".
     3. **Pass 2 (Mandatory Post-Fix Re-Verification)**: After your LAST edit, you **MUST** call `ui_preview_screenshot(fullPage: true, viewport: "desktop")` AND `ui_preview_screenshot(viewport: "mobile")` to confirm 0 remaining visual defects before finishing.
   - Require explicit user confirmation before `project_delete` (`confirm: true`) or destructive database migrations.

## Layer Reference Guides (Load on Demand)

- [references/data-layer.md](references/data-layer.md) — Entities, Structures (DTOs), Variables, & TypeRefs
- [references/logic-and-api.md](references/logic-and-api.md) — Repository/Server/Client Actions, Exposed Services, & Request/Response Contracts
- [references/interface-design.md](references/interface-design.md) — Design Tokens, `uiComponent` (`componentId`), Reusable `block`s (`blockInstance`), Assets, & Screen Binding
- [references/project-workflow.md](references/project-workflow.md) — End-to-end 22-element coverage matrix
