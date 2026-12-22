# Data Layer Guide (`entity`, `structure`, `variable`)

Build the **Data** layer first so every Logic action and Interface screen binds to typed contracts instead of hardcoded strings.

## 1. Entities (`data_upsert_entity`)
- Use `entity` for persisted database tables (or static enum tables with `isStatic: true` + `records`).
- Enable `trackTimes: true` for audit timestamps (`CreatedAt`, `UpdatedAt`) and `deleteMode: "soft"` when auditability is required.
- Foreign keys use `dataType: "identifier"` with `refEntityId` pointing to the target entity's `id`.

## 2. Structures / DTOs (`data_upsert_structure`) — Schema Only
- Structures are **strictly schema-only** (NEVER attach `value`, `records`, or `sampleRecords`).
- Enforce unidirectional flow **`Data => Logic => Interface`** (and `Data => Repository => Logic => Handlers` on backend):
  - `layer: "data"`: Data Structures for `clientVariable`, `sessionVariable`, `serverVariable`, and shared across Logic & Interface. May ONLY reference other `data` structures.
  - `layer: "logic"`: API request/response DTOs, `exposedService` payloads, and `screen` / `block` `locals` or `inputs`. May reference `data` or `logic` structures (never `repository`).
  - `layer: "repository"`: query/projection shapes returned by `repositoryAction`s (isolated to `repository`).
- Always give every attribute a unique `id`, `name`, and `dataType` (`text`, `integer`, `decimal`, `boolean`, `date`, `datetime`, `identifier`, `structure`, `list`).

## 3. Variables (`data_upsert_variable`) — Data Only
- Variables are **strictly data-only** (NEVER attach inline `attributes` — define fields in a `layer: "data"` structure).
- `siteProperty`: environment/configuration values (primitives).
- `serverVariable`: server-side typed state (primitives like `text`/`integer`/`boolean` OR `structure`/`list` of `layer: "data"` structure).
- `clientVariable`: persisted browser state (`localStorage`, primitives OR `structure`/`list` of `layer: "data"` structure).
- `sessionVariable`: tab-scoped browser state (`sessionStorage`, primitives OR `structure`/`list` of `layer: "data"` structure).

## 4. Guard Auto-Fix Rule
- If `project_validate` reports `invalid_variable_type`, `invalid_structure_layer`, `structure_has_data`, `variable_has_inline_schema`, or `reverse_layer_dependency`, **fix immediately** before continuing or reporting to the user.
