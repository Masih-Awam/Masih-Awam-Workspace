# Logic & API Layer Guide (`flow`, `exposedService`, `clientAction`)

Model **Logic** after Data so every endpoint and UI button executes real, validated flows.

## 1. Separation of Concerns
- **`repositoryAction`**: Data access only (CRUD, `aggregate`, `sql`). `sql` node MUST use `props.sql` (NOT `props.query`), and parameters MUST use `layer: "repository"` structures ONLY (never `layer: "data"` or `layer: "logic"`). Never called directly by screens.
- **`serverAction`**: Business rules, validation, `raiseException` (mapped to RFC 9457 Problem Details), and orchestration calling `repositoryAction`s via **`type: "runRepositoryAction"`** (use `type: "runServerAction"` only when calling another `serverAction`).
- **`exposedService` (`api_upsert_exposed_service`)**: Exposes `serverAction`s as typed REST endpoints (`method`, `path`, `actionId`, `auth`) with OpenAPI 3.1.0 contracts. **NEVER create `exposedService` in `backend` OR `fullstack` projects unless the user explicitly asks to expose a REST API, webhook, or external service endpoint.**
- **`clientAction`**: Frontend event handlers (`ownerId` = screen/block ID for Screen/Block Actions, or omitted for Shared Client Actions in `Logic -> Client Actions`) invoked by screen lifecycle (`handlers.onInitialize`, `handlers.onReady`), widget events (`onClick`, `onSubmit`), or `runClientAction`.
- **Imported Services**: Both `frontend` and `fullstack` projects can consume Exposed Services from other projects via `project_manage_imports` + `callServiceOperation`.

## 2. Flow Graph Rules (`logic_upsert_flow`)
- Every flow must have a `start` node and at least one terminal `end` or `raiseException` node.
- Always connect nodes via valid `edges` (`{ from, port, to }`).
- Leave `x` and `y` at `0` when generating flows via MCP so the Go engine runs deterministic layered DAG auto-layout for clean visual diagrams in Studio.

## 3. Request / Response Contract Pattern
1. Define `CreateFooRequest` and `FooResponse` via `data_upsert_structure` (`layer: "logic"` or `"data"`).
2. Create `ServerAction` with typed `inputs` (using `refStructureId`) and `outputs`.
3. **Only if explicitly requested by the user**, expose via `api_upsert_exposed_service` (`POST /api/foo` -> `actionId`).
4. In `Shared Client Action` (`ownerId` omitted), call `runServerAction` (for internal fullstack) or `callServiceOperation` (for Imported Services / explicitly exposed APIs).
5. In `Screen Action` (`ownerId = screenId`, wired to `onInitialize` / `onReady` / widget `onClick`), call `runClientAction` -> `assign` response to `screen.locals` -> `feedbackMessage` or `navigate`.

### Full-Stack Next.js (`kind: "fullstack"`, `stackId: "nextjs"`)
- Codegen emits strict TypeScript **Next.js App Router** with **Native SQL** (`pg` / `mysql2` + migrations), **Hybrid Backend**:
  - `"use server"` Server Actions in `src/lib/server-actions.ts` for internal server calls.
  - Route Handlers in `src/app/api/**/route.ts` when `exposedService` REST endpoints are explicitly requested.
- **Auth / Public Route Guard**: When an `exposedService` IS created, every operation MUST either configure an auth action OR explicitly set `allowAnonymous: true` — otherwise `nodejs.ValidateProtectedRoutes` rejects codegen and publish.
- For `fullstack` projects, always implement and connect the OutSystems-style vertical chain (`UI Widget / Screen onInitialize -> Screen Action -> Shared Client Action (via runClientAction) -> Server Action (via runServerAction) -> Repository Action (via runRepositoryAction) -> Entity`); populate dynamic UI data via Client Actions (`screen.locals`), never leave static template data or mock-only `assign` + `feedbackMessage` disconnected from backend Server Actions.

## 4. Client Navigation, Toast Feedback & Edge Ports
- **Edge ports**: Linear edges MUST use `port: "out"` (never `"next"`). Branching uses `"true"`/`"false"` (`if`) and `"each"`/`"done"` (`forEach`).
- **`navigate` node**: `type: "navigate"`, `props: { screenId: "<target-screen-id>" }` (use the screen element's `id`, NOT its route path; create screens before or update `screenId` right after).
- **`feedbackMessage` node**: `type: "feedbackMessage"`, `props: { message: '"Saved!"', messageType: "success" }` (`success` | `info` | `warning` | `error`).
- **UI navigation**: Use `type: "link"` with `props: { label: '"Dashboard"', screenId: "<target-screen-id>" }`, or `type: "button"` with `props: { label: '"Open"', onClick: "<clientAction.id>" }`. Never put `props.navigate` on a `container`.
- **Expression quoting**: String literal props (`text`, `label`, `name` on `icon`, `ariaLabel`, `message`, `title`, `description`, `placeholder`) are Studio expressions and MUST be quoted (e.g. `'"Dashboard"'`, `'"layout-dashboard"'`).

## 5. `assign` Node Schema & Expression / List Functions
- **`assign` node item schema**: Every entry in `assignments` MUST use `variableId` (ID of a `clientVariable`, `sessionVariable`, or screen `local`), optional `field`, and `value` (expression). **NEVER** use `"target"`.
  ```json
  { "variableId": "var-sessions", "value": "ListUpdateWhere(Sessions, \"id\", \"s2\", \"status\", \"Disetujui\")" }
  ```
- **Operators**: `+`, `-`, `*`, `/`, `=`, `<>`, `<`, `>`, `<=`, `>=`, `and`, `or`, `not`, parentheses `()`.
- **Built-in Expression Functions**:
  - **Conditional**: `If(condition, whenTrue, whenFalse)` (e.g. `If(BillingCycle = "monthly", "$12", "$10")`).
  - **Dynamic Choice / State Props**: `variant`, `size`, `status`, `disabled`, `loading`, `invalid`, `pressed`, and `checked` also support `If(...)` and comparison expressions (e.g. `variant: 'If(BillingCycle = "monthly", "secondary", "ghost")'`, `disabled: "Count = 0"`).
  - **List**: `Length(list)`, `ListAppend(list, item)`, `ListRemoveAt(list, index)`, `ListSetAt(list, index, item)`, `ListFind(list, keyField, keyValue)`, `ListGetField(list, keyField, keyValue, field)`, `ListUpdateWhere(list, keyField, keyValue, field, newValue)`.
  - **Text**: `Trim(s)`, `ToUpper(s)`, `Substr(s, start, len)`, `Index(s, search)`.
- **Persisting State**: Assigning to a `clientVariable` / `sessionVariable` automatically persists across actions and screens in Studio Preview & 1-Click Publish.
