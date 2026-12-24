# MCP & Agent Skills Architecture

## 1. Overview & Standalone Boundary

Masih Awam Workspace uses a **dual-surface model-driven architecture**:

- **Human Surface**: Visual drag-and-drop Studio SPA (`apps/`) for ERD, backend flow graphs, and React/shadcn screens.
- **Agent Surface**: Native **Model Context Protocol (MCP)** server embedded directly inside the single Go binary (`mawam`) using the official [`github.com/modelcontextprotocol/go-sdk`](https://github.com/modelcontextprotocol/go-sdk).

Both surfaces read and mutate the canonical project model (`domain.Project.Data`) through a shared Go domain engine (`backend/internal/studio/`). Not every Studio runtime or interactive debugging feature is exposed over MCP; see Section 5 for the transport-separated parity matrix and documented gaps.

> [!IMPORTANT]
> **Standalone (Zero Nexus Coupling):** All MCP transports, authentication (local CLI / OIDC), project storage, codegen, migrations, and OS sandboxing run inside `Masih-Awam-Workspace` with zero runtime or auth dependency on `Masih-Awam-Nexus`.

## 2. System Topology

```mermaid
flowchart TB
  subgraph Agents["AI Coding Agents (Claude Code / Cursor / Gemini CLI / Antigravity)"]
    Skill["Agent Skill (SKILL.md + references/)\nPlaybook: SOP, catalogs & safety gates"]
    Client["MCP Client"]
    Skill -. "progressive disclosure" .-> Client
  end

  subgraph Mawam["Single Go Binary: mawam (Standalone, No Nexus)"]
    Stdio["mawam mcp (stdio transport)\nValidation & codegen only"]
    HTTP["POST/GET /mcp (Streamable HTTP + OAuth 2.1)\nFull sandbox publish verifier"]
    MCPCore["MCP Server Layer (modelcontextprotocol/go-sdk)\n12 Resources + 36 Semantic Tools"]
    Studio["Studio Domain Engine (backend/internal/studio/)\nIR Mutators + Validators + Auto-Layout + OCC"]
    Existing["Go Backend Services (server.go)\nCodegen | Sandbox Verifier | Assets | Dependency Audit"]
    Store[("Project Store (SQLite / Postgres / MySQL / File)\ndomain.Project.Data + Version")]
    SSE["Event Bus (SSE: /api/v1/projects/:project/events)"]
  end

  subgraph Browser["Studio Web UI (React + Zustand)"]
    Canvas["Drag-and-Drop Canvas\nERD | Flow Graph | Screen Builder | Data Tab | Client Debugger"]
  end

  Client -- "JSON-RPC 2.0" --> Stdio
  Client -- "JSON-RPC 2.0" --> HTTP
  Stdio --> MCPCore
  HTTP --> MCPCore
  MCPCore --> Studio
  MCPCore --> Existing
  Canvas -- "REST /api/v1/projects" --> Studio
  Studio --> Store
  Store --> SSE
  SSE -- "project.updated" --> Canvas
```

## 3. Transports & Security

| Dimension | Local `stdio` (`mawam mcp`) | Remote `Streamable HTTP` (`POST/GET /mcp`) |
| --- | --- | --- |
| **Target Clients** | Local CLI/IDE agents (Claude Code, Cursor, Gemini CLI, Antigravity) | Remote/cloud agents & multi-client Studio sessions |
| **Wire Format** | Newline-delimited JSON-RPC 2.0 over `stdin`/`stdout` (`stderr` for logs) | Single `/mcp` endpoint (`POST` JSON / request-scoped SSE, `GET` SSE notifications) |
| **Authentication** | Local OS user / workspace permissions | **OAuth 2.1** + **RFC 6750** Bearer + **RFC 8707** Resource Indicators + **RFC 9728** Protected Resource Metadata |
| **Identity Provider** | Implicit local operator | Local `mawam` OIDC (`/.well-known/openid-configuration`, `/oidc/authorize`, `/oidc/token`, S256 PKCE) |
| **Sandbox Verifier** | None (`project_verify_publish` returns `codegen_only`, never `verified=true`) | Wired to `server.runMCPPublish` (build, lint, tests, coverage, browser checks) |
| **Cancellation** | `notifications/cancelled` | HTTP response stream close |

## 4. Registered MCP Surface (12 Resources & 36 Tools)

### A. MCP Resources (12 Total: 6 Static + 6 Templates)

Agents inspect project structure incrementally instead of pulling raw project JSON blobs:

| Type | URI / Template | Purpose |
| --- | --- | --- |
| Static | `workspace://projects` | List all projects (`id`, `name`, `kind`, `stackId`, `version`, `updatedAt`) |
| Static | `workspace://catalogs/widgets` | Valid shadcn/ui widget types, allowed children, property schemas, and responsive viewport schema (`desktop`, `tablet`, `mobile`) |
| Static | `workspace://catalogs/patterns` | Reusable UI pattern templates and scaffold blueprints |
| Static | `workspace://catalogs/flow-nodes` | Valid backend/client flow node types, ports, and config schemas |
| Static | `workspace://catalogs/stacks` | Available project kinds, stacks, frameworks, and DB engines |
| Static | `workspace://catalogs/expressions` | Built-in expression functions (Text, Math, Date and Time, Conversion, Logic) and operators |
| Template | `workspace://projects/{id}/outline` | Folder tree + compact index of project elements |
| Template | `workspace://projects/{id}/elements/{elementId}` | Full definition of a single element (entity, flow, screen, widget tree, test suite) |
| Template | `workspace://projects/{id}/diagnostics` | Current validation errors and warnings for the project |
| Template | `workspace://projects/{id}/components` | Reusable UI component definitions in the project |
| Template | `workspace://projects/{id}/blocks` | Reusable layout block definitions in the project |
| Template | `workspace://projects/{id}/contracts` | Exposed/external API contracts and schema summaries |

### B. Semantic MCP Tools (36 Total)

Tools are high-leverage semantic operations with strict `inputSchema`, deterministic `outputSchema`, `ToolAnnotations`, and actionable errors (`pointer`, `detail`, `hint`).

| Domain | Count | Registered Tools | Notes & Safety Annotations |
| --- | --- | --- | --- |
| **1. Project & Validation** | 13 | `project_list`, `project_create`, `project_get_outline`, `project_get_element`, `project_update_settings`, `project_manage_folders`, `project_manage_imports`, `project_delete_element`, `project_delete`, `project_validate`, `project_dependency_graph`, `project_verify_publish`, `skills_route` | Read-only tools set `readOnlyHint: true`; `project_delete` sets `destructiveHint: true`; `project_verify_publish` returns structured `checks[]` (`validation`, `codegen`, `build`, `lint`, `tests`, `coverage`, `browser`). |
| **2. Data Layer** | 5 | `data_upsert_entity`, `data_upsert_entity_diagram`, `data_upsert_sql_query`, `data_upsert_structure`, `data_upsert_variable` | Schema/model authoring only (regular & static entities, ERD diagram layouts, standalone SQL queries, structures, site/server/client/session variables). |
| **3. Logic & APIs** | 5 | `logic_upsert_flow`, `logic_mutate_flow`, `logic_upsert_timer`, `api_upsert_exposed_service`, `api_upsert_external_service` | Shared & Screen/Block-owned flows (`ownerId`), incremental flow graph mutations, timers, exposed APIs, and external service definitions. |
| **4. Interface & Visual QA** | 8 | `ui_update_design_tokens`, `ui_upsert_screen`, `ui_upsert_block`, `ui_upsert_component`, `ui_mutate_widget_tree`, `ui_preview_screenshot`, `web_reference_screenshot`, `web_reference_inspect` | Screens, blocks, reusable UI component definitions, widget trees, and pure-Go CDP engine (`mcp_screenshot_cdp.go`) for `fullPage`, `scrollY`, and preloader bypass. |
| **5. Assets & Testing** | 5 | `asset_list`, `asset_upsert_image`, `asset_upsert_model`, `asset_upsert_file`, `tests_upsert_suite` | Organized asset folders and AAA `testSuite` definitions. |

## 5. Transport-Separated Parity Matrix

Status legend: **Yes** = the acceptance operation has repeatable evidence on that surface; **Partial** = the path exists but a required step is missing or not exercised; **No** = no capability is exposed; **Unverified** = no reliable evidence was collected. These are evidence statuses, not completion claims. Rows are kept separate for Studio, HTTP MCP, and stdio MCP because a tool appearing in a catalog does not prove its write path or a visual workflow.

| ID | Capability | Studio UI | HTTP MCP | stdio MCP | Evidence or remaining gap |
| --- | --- | --- | --- | --- | --- |
| LC-01 | Entity and table creation | Yes | Yes | Unverified | Studio Data controls and the HTTP inventory fixture create `Item` and `StockMovement`; stdio creation was not repeated. |
| LC-02 | Attributes and data types | Yes | Yes | Unverified | Studio and HTTP fixture cover text, decimal, integer, identifier, required, and entity-reference fields. |
| LC-03 | Static entities and sample records | Partial | Yes | Unverified | Studio manually added one live row per table, but static-entity sample records are not confirmed; HTTP `sampleRecords` are exercised. |
| LC-04 | Entity diagrams | Unverified | Yes | Yes | `LC-04_EntityDiagramRoundTrip` exercises create/partial-update via HTTP and stdio. |
| LC-05 | Structures and DTOs | Unverified | Partial | Partial | `data_upsert_structure` is exercised in MCP tests and HTTP fixture setup; no stdio round trip. |
| LC-06 | Client, server, and session variables | Unverified | Partial | Partial | Tool and draft diagnostics have SDK tests; no independent transport round trip. |
| LC-07 | Visual Aggregate | Unverified | Partial | Partial | Flow catalog publishes Aggregate properties; guided configuration and result inspection remain untested. |
| LC-08 | Join, filter, sort, and metrics | Unverified | Partial | Partial | The node accepts generic properties; guided controls and computed results are not verified. |
| LC-09 | SQL editor | Unverified | Yes | Yes | `LC-09_SqlQueryRoundTrip` exercises saved query edits over both transports. |
| LC-10 | Browse and edit live rows | Yes | No | No | Visual Data tab created one row per table; model/sample records are distinct from live rows and no MCP live-row tool exists. |
| LC-11 | Flow canvas | Unverified | Yes | Yes | Inventory fixture creates a server action; cross-process graph edits run in `LC-B09_B10`. |
| LC-12 | Connect and disconnect | Unverified | Yes | Yes | `LC-B09_B10_IncrementalFlowMutations` exercises edge disconnect/connect. |
| LC-13 | If, Switch, and For Each | Unverified | Partial | Partial | E2E covers an `if` branch; switch/foreach behavior is not exercised. |
| LC-14 | Assign | Unverified | Partial | Partial | Node type is catalogued; no transport round trip asserts assignment evaluation. |
| LC-15 | Server Action | Unverified | Yes | Partial | HTTP fixture creates `SaveItem`; stdio edits its graph but does not author it. |
| LC-16 | Client Action | Unverified | Yes | Partial | HTTP fixture creates screen actions; stdio action authoring is not separately exercised. |
| LC-17 | Inputs, outputs, and locals | Unverified | Partial | Partial | MCP SDK regression checks omission preservation and explicit clearing; real-transport semantic round trip remains open. |
| LC-18 | Exceptions | Unverified | Yes | Partial | HTTP fixture contains `raiseException`; stdio does not create that branch. |
| LC-19 | Role check | Unverified | Partial | Partial | Node is in the catalog; no real-transport configured role-check flow is tested. |
| LC-20 | Timers | Unverified | Partial | Partial | Timer mutation has MCP SDK coverage; separate transport verification is open. |
| LC-21 | Workflow and human approval | Unverified | Partial | Partial | Workflow/approval nodes are catalogued; execution and approval lifecycle are not verified. |
| LC-22 | Consume external API | Unverified | Partial | Partial | External-service upserts are tested through MCP ClientSession; the external call itself is not run. |
| LC-23 | Expose REST API | Unverified | Partial | Partial | Exposed-service mutation is covered in MCP SDK tests; no transport-backed request execution is shown. |
| LC-24 | JSON serialization and parsing | Unverified | Partial | Partial | Nodes are catalogued; no real-transport serialization flow is executed. |
| LC-25 | Screens and routes | Unverified | Yes | Yes | `LC-B01_PartialScreenRename` checks route/access preservation across both MCP transports. |
| LC-26 | Reusable blocks | Unverified | Yes | Yes | `LC-B02_BlockRenameAndSingleHandlerClear` checks two mounts and one explicit handler clear. |
| LC-27 | Widget insertion and movement | Unverified | Yes | Yes | Both transports insert a bound button, move it to form index zero, and delete it. Studio reloads verify order and restoration in `TestStudioWidgetAndActionRoundTripE2E`. |
| LC-28 | Style inspector | Unverified | Partial | Partial | Structured style patch/clear has SDK regression coverage; no transport-backed inspector workflow. |
| LC-29 | Responsive layouts | Unverified | Yes | Yes | `LC-29_ResponsiveViewportSchemaDiscovery` checks the discoverable schema on both transports. |
| LC-30 | Data binding | Unverified | Partial | Partial | Generic expression/property bindings exist; guided binding discovery is incomplete. |
| LC-31 | Button to Client Action | Unverified | Yes | Yes | Both transports bind a second button to OnSaveClick and edit the original button and feedback node. Reload checks the binding and graph, not database execution. |
| LC-32 | Screen lifecycle | Unverified | Yes | Partial | HTTP fixture saves lifecycle handlers; stdio does not exercise lifecycle edits. |
| LC-33 | Block events and parameters | Unverified | Partial | Partial | Block contract is covered for preservation/clear; cross-transport authoring of event payloads is not. |
| LC-34 | Forms, lists, and conditional rendering | Unverified | Yes | Partial | HTTP inventory fixture creates form/list widgets; stdio path does not create them. |
| LC-35 | Reusable UI component definitions | Unverified | Yes | Yes | `LC-35_UIComponentRoundTrip` covers mutation and invalid input over both transports. |
| LC-36 | Theme and design tokens | Unverified | Partial | Partial | Design-token mutation is registered; no transport-backed parity assertion is listed here. |
| LC-37 | Screen templates | Unverified | Partial | Partial | Pattern insertion exists; template-to-reopened-screen parity is not exercised over both transports. |
| LC-38 | Expression editor | Unverified | Yes | Yes | `LC-38_ExpressionCatalogDiscovery` checks function/operator discovery on both transports. |
| LC-39 | Diagnostics | Unverified | Yes | Yes | `LC-B06_ValidationRejectionAndDraftBlock` checks invalid edits, draft warnings, and publish blocking. |
| LC-40 | Dependency graph | Unverified | Partial | Partial | `project_dependency_graph` is registered; no cross-transport graph assertion is included. |
| LC-41 | Run action and inspect trace | Unverified | No | No | Studio execution trace exists in the client debugger; MCP has no flow runner or trace tool. |
| LC-42 | Pause and resume at breakpoints | No | No | No | No suspended flow execution or breakpoint control is implemented. |
| LC-43 | Step into, over, and out | No | No | No | No execution stepping controls are implemented. |
| LC-44 | Inspect paused variables | No | No | No | No suspended execution context is available. |
| LC-45 | Author automated test suites | Unverified | Yes | Unverified | Publish E2E authors test suites via HTTP; stdio authoring and Studio review are not covered. |
| LC-46 | Publish verification | Partial | Partial | Partial | HTTP adapter uses a sandbox stub; the baseline generated Next.js build failed on a route collision. A separate local preview patch was tested outside the sandbox. stdio is strictly `codegen_only`. |
| LC-47 | Generate CRUD screens from an entity | No | No | No | No entity-to-list/form/action generator exists; manual wiring does not satisfy this capability. |

### Engineering findings LC-B01–LC-B12

| ID | Result and repeatable evidence | Remaining limitation |
| --- | --- | --- |
| LC-B01 | Partial screen rename preservation: `TestStudioMCPInventoryParityE2E/LC-B01_PartialScreenRename`. | UI stale-tab reconciliation remains a separate visual check. |
| LC-B02 | Block rename, two mounts, explicit single handler clear: `.../LC-B02_BlockRenameAndSingleHandlerClear`. | Interactive exercise of both mounts is not run in browser. |
| LC-B03 | If-Match stale save returns 409 and leaves the winner persisted: `.../LC-B03_StaleHTTPPutConflict`. | Verified in Chromium against live `mawam`: competing stdio rename bumped version `v3` -> `v4`, stale `PUT` with `If-Match: "v3"` returned `409 Conflict` (`version_conflict`), and winning revision remained persisted. |
| LC-B04 | Two writers at revision N yield one commit and one expected/current-version conflict; saved layout is compared before/after: `.../LC-B04_ConcurrentCrossProcessRace`. | No known gap in the tested shared FileProjectStore path. |
| LC-B05 | Codegen-only, failed build, missing checks, TypeScript-only build rejection, and complete sandbox-stub response have tests in `publish_tool_test.go` and `studio_mcp_publish_e2e_test.go`. | The HTTP E2E callback is stubbed; a real unstubbed fullstack browser run remains unverified. |
| LC-B06 | Validation diagnostics propagate through UI/data/logic wrappers; HTTP/stdio parity and incomplete drafts block publish: `TestMCPUIMutationOutputsExposeDraftDiagnostics`, `TestMCPDataAndLogicMutationOutputsExposeDraftDiagnostics`, `LC-B06_ValidationRejectionAndDraftBlock`. `entityRef` columns are hard-rejected (`invalid_entity_reference_type`) without bumping revision. Missing/empty `identifier` `refEntityId` emits draft error `missing_entity_ref` at `/elements/{i}/attributes/{j}/refEntityId` and blocks `project_verify_publish` with `blocked_by_validation` (`validation=failed`, `codegen=skipped`). Padded `refEntityId` (`" ent-item "`) fails exact lookup and is rejected with `dangling_entity_ref` across Studio PUT, HTTP MCP, and stdio MCP without bumping revision (`TestValidateProjectIdentifierRefCases`, `TestIdentifierRefValidationParityAndPublishBlockE2E`). | Full visual review of draft warning presentation is not included. |
| LC-B07 | Go catalog IDs/layers/ports are checked against the shared TS registry manifest; `LC-B07_B08_CatalogDiscovery` discovers Aggregate schema. | Guided Aggregate configuration and execution are not yet end-to-end. |
| LC-B08 | Primitive IDs and curated component aliases are checked against TS registries; widget discovery runs via stdio E2E. | Pattern coverage and invalid nesting across UI/HTTP/stdio are not all demonstrated. |
| LC-B09 | Insert, patch, move, connect, disconnect, and remove/reconnect operations preserve untouched graph nodes: `LC-B09_B10_IncrementalFlowMutations`. | None in the tested graph path. |
| LC-B10 | Invalid outgoing port is rejected without version bump; targeted graph diagnostic pointer is covered by `TestMCPFlowGraphErrorsKeepTargetedPointer`. | Additional negative cases are covered by package tests, not all duplicated on both transports. |
| LC-B11 | Connected SSE events include project ID/version; connected stdio write and offline catch-up are verified in `LC-B11_CrossProcessSSELiveSync`. `parseProject` (`apps/src/domain/projects-api.ts`) normalizes `screen`/`block` widget trees via exported `sanitizeWidgets` (`apps/src/domain/migrate.ts`), covering initial load, reload, and SSE. Empty containers without `children` render safely in `NavigatorDrawer` and `WidgetPreviewNodes` (`navigator-remote-sync.test.tsx`, verified live in Chromium with `EmptyReview`). | The Go E2E drives watcher polls deterministically. |
| LC-B12 | Shared fixture parity is checked against live Go catalogs and TypeScript exports. Repeat with Go `TestGoCatalogMatchesSharedTypeScriptRegistryManifest` / `TestGoCatalogParityCheckDetectsMissingManifestEntry` and Vitest `catalog-registry-parity.test.ts`. | The fixture is a curated contract; changes require updating it with both catalog owners. |

Repeatable checks (from the repository root):

```sh
cd backend && go test -count=1 -run='TestStudioWidgetAndActionRoundTripE2E|TestIdentifierRefValidationParityAndPublishBlockE2E|TestStudioMCPInventoryParityE2E|TestStudioMCPCatalogAndValidationParityE2E|TestMCPVerifyPublishAcrossRealHTTPAndStdioTransportsE2E' ./test
cd backend && go test -count=1 ./internal/studio ./internal/mcpserver
npm test --prefix apps -- --run test/domain/catalog-registry-parity.test.ts test/domain/widgets.test.ts test/features/studio/navigator-remote-sync.test.tsx
```

The HTTP/stdio integration tests launch a real HTTP MCP server and a separate `mawam mcp` child against the same temporary FileProjectStore. The publish E2E uses a thread-safe sandbox stub for callback results, so its complete-success assertion verifies the HTTP tool’s conversion/readiness logic, not an actual build or browser. The Next.js verifier runs a production build, starts the preview on loopback, and checks each route at desktop and mobile sizes. Its route/HTTP failure behavior has focused tests, but the generated full-stack app is not currently verified end to end; see the diagnostic below.

### Inventory CRUD persistence, visual authoring, and verification limits

- Studio PUT, HTTP MCP, and stdio MCP reject the unsupported entity column type `entityRef` (`invalid_entity_reference_type`) without advancing the revision. Use `identifier` with `refEntityId`.
- Missing/empty `identifier` `refEntityId` remains saveable as an incomplete draft, surfaces `missing_entity_ref` at `/elements/{i}/attributes/{j}/refEntityId`, and blocks `project_verify_publish` with `blocked_by_validation` (`validation=failed`, `codegen=skipped`) on both HTTP and stdio MCP. Non-empty unknown or whitespace-padded references (e.g. `" ent-item "`) fail exact lookup and are rejected as `dangling_entity_ref` without advancing the revision on Studio PUT, HTTP MCP, and stdio MCP.
- **Issue #3 visual authoring completed so far through Studio controls (no screen, widget, binding, or flow definitions injected through APIs or source)**:
  - The New Project wizard installed Node.js `26.15.1`; Full-stack → Next.js then allowed Continue. The earlier proxy/TLS installation failure was fixed in commit `1586c824405da6236bf4ac04b5d64928b1af1bb2`.
  - Created `Item` with `Sku` Text and `Qty` Integer, and `StockMovement` with `ItemId` Identifier referencing `Item` and `Delta` Integer. Applied the SQLite schema to `data/app.db` through the Studio migration preview and journal. Confirmed live rows `SKU-001 = 12` and `SKU-002 = 25` in the Data UI.
  - Through the visual flow editor, created `RepositoryItemRow`, `ListItems` (Item.List), `LoadItems` (server), `LoadStock` (client), and the `StockList` screen at `/stocklist`. `StockList` binds List.Source to `StockItems`, renders `Current.Sku` and `Current.Qty`, and has `LoadStock` assigned to On Initialize and On Ready. A visible Run of `LoadStock` returned the two live SQLite rows.
  - Added a visible `SearchSku` input (`StockListForm.Input`, placeholder `Filter by SKU`). Search filtering is not yet wired: the expression editor exposes no array-filter helper, and the visible repository filter editor did not expose row fields for the existing no-input list action. The empty `SaveItem` Repository Action is present but the selected-row edit and Save-to-update flow is unfinished.
- **Verified code and regression evidence (not an end-to-end publish claim)**:
  - `cd backend && ../.toolchain/go1.27.3/bin/go test ./...` passed.
  - `go vet` passed for `internal/codegen/ir`, `internal/codegen/nextjs`, `internal/connector/sqlite`, `internal/http`, `internal/sandboxd`, and `internal/toolchain`.
  - Frontend tests for `ui-preview-runner`, `frontend-shells`, and `workspace-shell` passed (3 files, 14 tests). `npm run build --prefix apps` and `git diff --check` passed.
  - Fixed the in-app Designer Preview lifecycle gap: it previously did not invoke On Ready/On Initialize on entry, leaving `StockItems` empty. The local preview runner now invokes the configured lifecycle action after state hydration, covered by `ui-preview-runner.test.tsx`. The rebuilt bundle was served, but the visible post-rebuild Preview retest remains blocked because restarting Studio invalidated its sign-in session.
  - Fixed publish generator mismatches in code: generated Biome config now matches pinned Biome 1.9.4, Next.js full-stack package dependencies use exact pins and include the declared imports, and the unsupported Vitest `--fsModuleCache` flag was removed. Focused code tests and Biome 1.9.4 validation passed. These changes have not yet been re-run through Studio's 1-Click Publish.
- **Latest full local quality-gate evidence (workspace based on `origin/dev` at `9690cf4`)**:
  - `gofmt -l backend/` returned no files; `cd backend && go vet ./...` passed.
  - `cd backend && golangci-lint run` with CI-pinned golangci-lint v2.16.0 passed with `0 issues` after fixing two unchecked `Close` results, a tagged-switch suggestion, and a capitalized error string.
  - `cd backend && go test -race ./...` passed across all packages, including `backend/test`. To avoid exhausting the 7.9 GB overlay filesystem, the completed run used `GOMAXPROCS=2 GOFLAGS=-p=1 GOCACHE=/dev/shm/go-build TMPDIR=/dev/shm`; the initial uncapped attempt hit `no space left on device` before completing.
  - `npm run lint --prefix apps` passed with `--max-warnings 0`. `npm run build --prefix apps && node scripts/sync-webui.mjs` passed. `npm test --prefix apps -- --run` passed (150 files, 1,191 tests). `npm audit --prefix apps` reported `found 0 vulnerabilities`.
  - The changed source/test files checked were all at most 800 lines (19 files; maximum 750 lines in `WorkspaceStudioShell.tsx`). `git diff --check` passed.
  - `govulncheck ./...` with govulncheck v1.11.0 exited 3. It found seven Go standard-library advisories in Go 1.27.3: GO-2026-7052 (`net/http/internal/http2`), GO-2026-7051 (`net/http`), GO-2026-7049 (`net/http`), GO-2026-7039 (`mime/multipart`), GO-2026-7038 (`encoding/json`), GO-2026-7037 (`net/http`), and GO-2026-6859 (`net/http`). The first six are fixed in Go 1.27.5; GO-2026-6859 is fixed in Go 1.27.4. It also found GO-2026-4950 in `github.com/valyala/fasthttp` 1.51.0 (fixed in 1.70.0) and GO-2026-4503 in `filippo.io/edwards25519` 1.1.0 (fixed in 1.1.1). Two module-only findings, with no vulnerable call path reported, are GO-2026-6865 and GO-2026-5841 in `github.com/klauspost/compress` 1.17.9 (fixed in 1.20.2 and 1.18.7 respectively). These gates were run on the tree at `9690cf4` plus the three lint-only Go fixes in this follow-up. No Go, toolchain, or dependency versions were changed in this continuation. The `govulncheck` gate remains failed and must be reported as such. The separate scope guardrail above still forbids upgrading the pinned full-stack dependencies for the upstream toolchain audit findings.
- **Browser verification blocker and remaining Issue #3 work**:
  - After the rebuilt `mawam serve` restarted, the prior browser session was invalidated. Visual browser control repeatedly failed with the exact error `gaas-browser node_repl sandbox cannot be disabled`, and the browser tool namespace was unavailable in the affected chat; the visible page remained at `/login`. No credentials were guessed, no authentication bypass was used, and no UI/data definitions were changed. Therefore there is no post-rebuild visual proof for Preview, filter/Clear, Save, browser reload, or live SQLite values, and no post-fix 1-Click Publish result.
  - B1 remains incomplete: `SearchSku` is present but the search input is not wired to `Item.List` `Record filter` or Clear. B2 remains incomplete: selected-row copy, edit form, `Item.Update`, validation, and Save-to-refresh wiring are unfinished. B3 remains unverified: no live browser proof of `SKU-001` 12 → 42 with `SKU-002` unchanged at 25 after reload. B4 remains unverified: 1-Click Publish / Start Server has not been rerun after the Biome/Next.js/Vitest fixes.
- **Still unverified for Issue #3**: end-to-end Save through the generated app and browser reload; the required `SKU-001` `12` → `42` update while `SKU-002` remains `25`; post-fix 1-Click Publish/Start Server; and the visible post-rebuild Preview result. The browser is currently at `/login` after the server restart. The earlier `InventoryR2` fixture CRUD proof is historical and does not satisfy these current through-Studio acceptance checks.
- **Remaining general MCP capability limits**: `LC-10` (no MCP live-row tool), `LC-42`–`LC-44` (no breakpoint pause, stepping, or paused variable inspection), `LC-46` (HTTP E2E uses a sandbox stub; stdio is strictly `codegen_only`), and `LC-47` (no automatic entity-to-CRUD screen generator).

## 6. Model Consistency & Safety Guarantees

1. **Shared Go Studio Engine (`backend/internal/studio/`)**: Element mutators, ID/reference checks, and invariant validators run in Go so Studio REST calls and MCP tool calls follow the same rules.
2. **Deterministic Auto-Layout**: When MCP creates or updates flow nodes or ERD entities without explicit `(x, y)` coordinates, the Go engine computes layered DAG positions (flows) or spaced grid positions (ERD).
3. **TrueChange Validation Parity**: `parity_validation.go` mirrors frontend `validate.ts` diagnostics (`{ pointer, detail, hint }`) before persistence.
4. **Optimistic Concurrency Control (OCC) + SSE Live Sync**: Every persisted `Project` carries a monotonically increasing `version` (`ETag`). Stale writes return `409 Conflict`, and mutations emit `project.updated` over `GET /api/v1/projects/:project/events`.
5. **Fail-Closed Publish Verification (`LC-B05`)**: `project_verify_publish` reports a structured `checks[]` array (`validation`, `codegen`, `build`, `lint`, `tests`, `coverage`, `browser`). Standalone `stdio` has no sandbox verifier attached and always returns `verified=false`, `publishReady=false`, `verificationStatus="codegen_only"` with sandbox checks marked `"unavailable"`.
6. **Human-in-the-Loop Guardrails**: Destructive MCP actions (such as `project_delete`) carry `destructiveHint: true`. Database schema migrations and row mutations remain gated in Studio with server-side SQL generation, preview, and rollback journaling (`AGENTS.md` §6).

## 7. Bundled Agent Skills (`agentskills.io`)

Bundled skills live under `backend/internal/webui/skills/` (embedded in `mawam` and routed via `skills_route`):

```text
backend/internal/webui/skills/
├── masih-awam-workspace/          # End-to-end SOP, Reactive Scoping & Publish gate
│   ├── SKILL.md
│   └── references/                # data-layer.md, logic-and-api.md, interface-design.md, project-workflow.md
├── data-logic-architecture/       # Data -> Logic -> Interface & AAA test coverage (>90%)
├── visual-qa-self-review/         # Pre-delivery visual diff & validation checklist
├── design-system-tokens/          # 6 style presets & WCAG/APCA contrast
└── art-direction-image-prompting/ # Asset reuse, photography & 3D/SVG art direction
```

## 8. Agent Build & Verification Loop

```mermaid
sequenceDiagram
  participant A as AI Agent
  participant CDP as Pure-Go CDP Engine
  participant MCP as Go MCP Server
  participant Pub as Publish Verifier (HTTP only)
  A->>CDP: web_reference_inspect & web_reference_screenshot
  A->>MCP: data_* / logic_* / api_* / ui_* / asset_* / tests_upsert_suite
  A->>MCP: project_validate (0 errors, 0 warnings)
  A->>CDP: ui_preview_screenshot (desktop & mobile)
  alt Streamable HTTP (sandbox attached)
    A->>Pub: project_verify_publish (validation + codegen + build + lint + tests + coverage + browser)
    Pub-->>A: verified=true, publishReady=true (when all required checks pass)
  else Standalone stdio (no sandbox verifier)
    A->>MCP: project_verify_publish (validation + codegen only)
    MCP-->>A: verified=false, publishReady=false, verificationStatus="codegen_only"
  end
```

## 9. Standards & References

- **Model Context Protocol (MCP)**: [modelcontextprotocol.io](https://modelcontextprotocol.io/) (`stdio` & `Streamable HTTP` transports, JSON-RPC 2.0)
- **Official Go MCP SDK**: [github.com/modelcontextprotocol/go-sdk](https://github.com/modelcontextprotocol/go-sdk) (`mcp`, `jsonrpc`, `auth`)
- **MCP Authorization**: OAuth 2.1, RFC 6750 (Bearer), RFC 8707 (Resource Indicators), RFC 9728 (Protected Resource Metadata), OIDC Discovery 1.0
- **Agent Skills Open Standard**: [agentskills.io](https://agentskills.io/) (`SKILL.md` progressive disclosure & `allowed-tools`)
- **Error & Patch Standards**: RFC 9457 (Problem Details for HTTP APIs), RFC 6902 (JSON Patch)
- **Tool Design Guidelines**: Anthropic Engineering — *Writing effective tools for agents* (`inputSchema`, `outputSchema`, `ToolAnnotations`, eval-driven iteration)
