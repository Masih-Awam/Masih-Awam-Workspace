---
name: data-logic-architecture
description: Enforces strict Data -> Logic -> Interface layering with normalized entities, typed DTO structures, REST service contracts, client actions, and loading/empty/error states. Use when designing backend models, APIs, or interactive screen flows.
metadata:
  author: masih-awam
  version: "2.0.0"
---

# Data & Logic Architecture (`Data -> Logic -> Interface`)

Never ship half-wired UI shells or mock-only buttons. Every interactive project — including landing pages — must model its Data and Logic cleanly with matching inputs and outputs.

## 1. Layer 1 — Data (`data_upsert_entity`, `data_upsert_structure`, `data_upsert_variable`)

- **Strict Unidirectional Flow (`Data => Logic => Interface` & `Data => Repository => Logic => Handlers`)**:
  - **Data Structures (`layer: "data"`)** define schema-only DTOs inside the **Data** layer and may ONLY reference other `data` structures (no `value`, `records`, or `sampleRecords`).
  - **Logic Structures (`layer: "logic"`)** may reference `data` or `logic` structures (never `repository`). **Repository Structures (`layer: "repository"`)** stay isolated to `repository`.
  - **Reverse Dependencies Forbidden**: Repository actions cannot call Server/Client/UI nodes, Server actions cannot call Client/UI nodes, and Data cannot depend on Logic or Interface.
- **Variables (`clientVariable`, `serverVariable`, `sessionVariable`)**: Strictly data-only (never inline `attributes`). Default to `text` and accept any primitive (`text`, `integer`, `boolean`, etc.) OR `dataType: "structure"` (with `refStructureId` pointing to a **`layer: "data"`** structure) OR `dataType: "list"` (with `item`). For `structure`/`list`, initial `value` must be valid JSON (`{...}` or `[...]`). Only `siteProperty` is restricted to primitives.
- **Canonical Identifier Names**: Every element name (`entity`, `structure`, `clientVariable`, `clientAction`, `asset`, `block`, `screen`) MUST be a valid identifier (`^[A-Za-z][A-Za-z0-9_]*$` — no spaces or hyphens, e.g. `ApexEngineV8`).

## 2. Layer 2 — OutSystems Reactive Scoping & Logic (`logic_upsert_flow`, `api_upsert_exposed_service`)

- **OutSystems Reactive Scoping Rule (MANDATORY)**:
  - **Screen/Block Local Variables vs Client Variables**: Put ALL transient UI/form state (modal open, active slide/tab, form inputs, submitted/loading flags) in `screen.locals` / `block.locals`. Reserve `clientVariable` (`localStorage`) strictly for persistent cross-session preferences (`Language`, `Theme`, `CookieConsent`).
  - **Screen/Block Actions (`ownerId`) vs Shared Client Actions**: Bind every widget `onClick`/`onSubmit` and lifecycle `handlers` (`onInitialize`/`onReady`) to an **owned Screen/Block Action** (`logic_upsert_flow` with `ownerId: screenId | blockId`) and declare explicit `inputs`/`outputs`/`locals` on it. Reserve shared `clientAction` (`ownerId` omitted) strictly for reusable logic invoked by Screen/Block Actions. Interactive Screens/Blocks or stateful/branching Client Actions left with `No parameters.` are flagged by TrueChange & `project_validate` (`screen_missing_parameters`, `action_no_parameters`).
  - **Block Isolation**: Blocks receive data via `block.inputs`, store internal state in `block.locals`, and notify parent screens via `block.events` (`triggerEvent`).
- **Complete Input/Output Wiring**: Every `clientAction` triggered by a form, toggle, filter, or CTA button MUST declare explicit `inputs` (when parameterized) and update bound screen/block `locals` or `clientVariable` via `assign` nodes, followed by a `feedbackMessage` (`success` / `info` / `error`) so every click produces real state changes and user feedback.
  - Canonical `assign` node item format: `{"variableId": "<var-id>", "field": "<optional-field>", "value": "<expression>"}` (e.g. `{"variableId": "<KoesiaState-id>", "field": "language", "value": "\"EN\""}`).
- **Backend / Fullstack**: Encapsulate DB reads/writes in `repositoryAction` (`sql` node MUST use `props.sql`, and parameters MUST use `layer: "repository"` structures ONLY — NEVER `layer: "data"` or `layer: "logic"`), validate inputs in `serverAction` (calling `repositoryAction` via `type: "runRepositoryAction"`, NEVER `runServerAction`), and return typed DTO outputs. **NEVER create `exposedService` (`api_upsert_exposed_service`) in `backend` OR `fullstack` projects unless the user explicitly asks to expose a REST API, webhook, or external service endpoint** (when requested, every operation must configure auth or set `allowAnonymous: true`). Both `frontend` and `fullstack` projects can consume Exposed Services from other projects via Imported Services (`project_manage_imports` + `callServiceOperation`).
- **Full-Stack Next.js (`kind: "fullstack"`, `stackId: "nextjs"`) End-to-End Requirement**: For `fullstack` projects, NEVER stop at a frontend-only prototype or client-only state. Every data-fetching or data-mutating UI button/screen MUST wire the OutSystems-style vertical chain: `UI Widget / Screen onInitialize -> Screen Action (ownerId = screenId) -> Shared Client Action (Logic -> Client Actions, ownerId omitted, via runClientAction) -> Server Action (via runServerAction) -> Repository Action (via runRepositoryAction) -> DB Entity`. UI screens MUST populate dynamic data via Client Actions (`handlers.onInitialize` / `handlers.onReady` -> Screen Action -> Shared Client Action -> Server Action -> `assign` to `screen.locals`), NOT leave static/hardcoded template values or hardcoded post-`runServerAction` assigns — plus AAA tests covering both backend and frontend layers.
- **Modular JS / 3D / GSAP Assets (`asset_upsert_file`)**: Store reusable `.js` (Three.js/GSAP), `.css`, or `.svg` modules inside organized `Assets` folders (`Scripts`, `Styles`, `Vectors`) and load them cleanly from `motionScript` (`libs.loadAsset(url)`) rather than dumping unorganized code.

## 3. Layer 3 — Screen State Completeness

Every data-driven screen MUST handle all 4 states explicitly:
1. **Loading**: Show `Skeleton` or `Spinner` while `callServiceOperation` is in flight.
2. **Empty**: Show an actionable empty state with a primary CTA when lists return `0` rows.
3. **Error**: Show contextual `Alert` / `feedbackMessage` (`error`) on failure without wiping form input.
4. **Success**: Render normalized data and confirm mutations with clear `feedbackMessage` (`success`).

## 4. Risk-Based AAA Unit Tests for Critical Behavior (`tests_upsert_suite`)

- Write and maintain meaningful `testSuite` coverage for critical actions (`clientAction`, `serverAction`, `repositoryAction`) and screens (`interface`) via `tests_upsert_suite`. During routine development, run focused checks; full suites and explicit publication verification run only on explicit user/owner request. Numerical coverage is optional diagnostic metadata — never a mandatory percentage gate.
- **No Tautology / Assertion-Free Tests**: `succeeded: true` alone or empty `assertions: []` is forbidden. Every test case MUST follow **AAA (Arrange–Act–Assert)**:
  - **Arrange**: Set `inputs` and/or `initialState` (e.g. `{"StudioState.currentLevel": 2}`) so each case runs in isolation.
  - **Assert**: Verify state/outputs/UI using `variableField`, `feedbackContains`, `outputField`, `errorContains` + `succeeded: "false"`, or `interface` `steps` (`expectText`, `expectVisible`, `expectUrl`).
- **Critical Branch & Edge Diversity**: For critical flows, cover the happy path, each important branch, boundary values (min/max, toggle ON/OFF), and negative/error cases. The explicit publication gate (`project_verify_publish`) requires passing critical tests with meaningful assertions and reports coverage diagnostically; publishing is manual-only.
