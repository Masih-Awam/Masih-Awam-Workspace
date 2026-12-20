# Logic & API Layer Guide (`flow`, `exposedService`, `clientAction`)

Model **Logic** after Data so every endpoint and UI button executes real, validated flows.

## 1. Separation of Concerns
- **`repositoryAction`**: Data access only (CRUD, `aggregate`, `sql`). Never called directly by screens.
- **`serverAction`**: Business rules, validation, `raiseException` (mapped to RFC 9457 Problem Details), and orchestration calling `repositoryAction`s.
- **`exposedService` (`api_upsert_exposed_service`)**: Exposes `serverAction`s as typed REST endpoints (`method`, `path`, `actionId`, `auth`) with OpenAPI 3.1.0 contracts.
- **`clientAction`**:
  - **Screen/Block Actions (`ownerId` = screen/block ID)**: Entry point for ALL widget events (`onClick`, `onSubmit`) and lifecycle handlers (`handlers.onInitialize`, `handlers.onReady`). Declare explicit `inputs`, `outputs`, and `locals` on the Screen/Block Action so parameters are visible and tracked under `Screens -> <Name>` in Studio.
  - **Shared Client Actions (`ownerId` omitted)**: Reusable frontend logic in the Logic tab called by Screen/Block Actions via `callAction`. NEVER bind widget `onClick`/`onSubmit` directly to a shared `clientAction`.

## 2. Flow Graph Rules (`logic_upsert_flow`)
- Every flow must have a `start` node and at least one terminal `end` or `raiseException` node.
- Always connect nodes via valid `edges` (`{ from, port, to }`).
- Leave `x` and `y` at `0` when generating flows via MCP so the Go engine runs deterministic layered DAG auto-layout for clean visual diagrams in Studio.

## 3. Request / Response Contract Pattern
1. Define `CreateFooRequest` and `FooResponse` via `data_upsert_structure` (`layer: "logic"`).
2. Create `ServerAction` with typed `inputs` (using `refStructureId` -> `CreateFooRequest`) and `outputs` (`FooResponse`).
3. Expose via `api_upsert_exposed_service` (`POST /api/foo` -> `actionId`).
4. In `ClientAction`, use `callServiceOperation` -> `assign` response to screen `locals` -> `feedbackMessage` or `navigate`.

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
