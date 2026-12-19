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

## 2. Layer 2 — Logic (`logic_upsert_flow`, `api_upsert_exposed_service`)

- **Complete Input/Output Wiring**: Every `clientAction` triggered by a form, toggle, filter, or CTA button MUST declare explicit `inputs` (when parameterized) and update bound `clientVariable` / screen `locals` via `assign` nodes, followed by a `feedbackMessage` (`success` / `info` / `error`) so every click produces real state changes and user feedback.
- **Backend / Fullstack**: Encapsulate DB reads/writes in `repositoryAction`, validate inputs in `serverAction` / `exposedService`, and return typed DTO outputs (`callServiceOperation` -> `assign` -> `navigate` / `feedbackMessage`).
- **Modular JS / 3D / GSAP Assets (`asset_upsert_file`)**: Store reusable `.js` (Three.js/GSAP), `.css`, or `.svg` modules inside organized `Assets` folders (`Scripts`, `Styles`, `Vectors`) and load them cleanly from `motionScript` (`libs.loadAsset(url)`) rather than dumping unorganized code.

## 3. Layer 3 — Screen State Completeness

Every data-driven screen MUST handle all 4 states explicitly:
1. **Loading**: Show `Skeleton` or `Spinner` while `callServiceOperation` is in flight.
2. **Empty**: Show an actionable empty state with a primary CTA when lists return `0` rows.
3. **Error**: Show contextual `Alert` / `feedbackMessage` (`error`) on failure without wiping form input.
4. **Success**: Render normalized data and confirm mutations with clear `feedbackMessage` (`success`).

## 4. Mandatory Unit Tests & >90% Coverage (`tests_upsert_suite`)

- Every action (`clientAction`, `serverAction`, `repositoryAction`) and screen (`interface`) MUST have a passing `testSuite` created via `tests_upsert_suite`.
- Cover all `if`/`switch` branches and assertions so Vitest passes 100% and 1-Click Publish measured coverage exceeds **90%** (`coveragePercent > 90`) with zero coverage warnings.
