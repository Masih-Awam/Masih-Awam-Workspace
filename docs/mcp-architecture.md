# MCP & Agent Skills Architecture

## 1. Overview & Runtime/Auth Boundary

Masih Awam Workspace uses a **dual-surface model-driven architecture**:

- **Human Surface**: Visual drag-and-drop Studio SPA (`apps/`) for ERD, backend flow graphs, and React/shadcn screens.
- **Agent Surface**: Native **Model Context Protocol (MCP)** server embedded directly inside the single Go binary (`mawam`) using the official [`github.com/modelcontextprotocol/go-sdk`](https://github.com/modelcontextprotocol/go-sdk).

Both surfaces use the shared Go domain engine (`backend/internal/studio/`) for Low-Code models and the canonical source service for High-Code projects. Not every Studio runtime or interactive debugging feature is exposed over MCP; see Section 5 for the transport-separated parity matrix and documented gaps.

> [!IMPORTANT]
> **Standalone engine vs configured SSO:** The canonical domain engine, local stdio MCP (`mawam mcp`), project/source storage, codegen, migrations, and OS sandboxing run inside `Masih-Awam-Workspace` without calling `Masih-Awam-Nexus` at request time. Local stdio uses the local OS-user trust boundary and has no authenticated user identity. Browser/Desktop sign-in uses the configured upstream Nexus OIDC provider (`OIDC_ISSUER`, default `https://masihawam.com/oidc`); after that SSO/PKCE sign-in, HTTP MCP accepts a Workspace-issued 24-hour Bearer token (or the sealed session cookie). There is no anonymous/local-password Nexus-less auth fallback.

## 2. System Topology

```mermaid
flowchart TB
  subgraph Agents["AI Coding Agents (Claude Code / Cursor / Gemini CLI / Antigravity)"]
    Skill["Agent Skill (SKILL.md + references/)\nPlaybook: SOP, catalogs & safety gates"]
    Client["MCP Client"]
    Skill -. "progressive disclosure" .-> Client
  end

  subgraph External["Configured upstream identity (browser/desktop sign-in only)"]
    IdP["Nexus OIDC provider (OIDC_ISSUER)\nAuthorization code + PKCE S256"]
  end

  subgraph Mawam["Single Go Binary: mawam (standalone engine + local stdio; HTTP sessions after configured Nexus SSO)"]
    Stdio["mawam mcp (stdio transport)\nLocal OS-user boundary · validation & codegen only"]
    HTTP["POST/GET/DELETE /mcp (Streamable HTTP)\nWorkspace Bearer/session auth · publish verifier when wired"]
    Auth["Auth BFF (/api/v1/auth/*)\nNexus SSO callback → sealed session / token minting"]
    MCPCore["MCP Server Layer (modelcontextprotocol/go-sdk)\nRegistered resources + semantic tools (Section 4)"]
    Studio["Studio Domain Engine (backend/internal/studio/)\nIR Mutators + Validators + Auto-Layout + OCC"]
    Existing["Go Backend Services (server.go)\nCodegen | Sandbox Verifier | Assets | Dependency Audit"]
    Store[("Canonical storage: file project store + source revisions\nApp DB: SQLite WAL / Postgres / MySQL for auth/history")]
    SSE["Event Bus + ProjectWatcher (SSE: project/catalog/resource invalidations, heads, cursors)"]
  end

  subgraph Browser["Studio Web UI (React + Zustand)"]
    Canvas["Drag-and-Drop Canvas\nERD | Flow Graph | Screen Builder | Data Tab | Client Debugger"]
  end

  Client -- "JSON-RPC 2.0" --> Stdio
  Client -- "JSON-RPC 2.0 + Bearer/session" --> HTTP
  Canvas -- "browser/desktop sign-in (PKCE S256)" --> IdP
  IdP -- "authorization code / callback" --> Auth
  Auth -- "sealed HttpOnly session / Workspace Bearer token" --> Canvas
  Canvas -- "REST /api/v1/projects + SSE" --> Studio
  Stdio --> MCPCore
  HTTP --> MCPCore
  MCPCore --> Studio
  MCPCore --> Existing
  Studio --> Store
  Store --> SSE
  SSE -- "connected / project.updated / source.updated / resource.updated / catalog.updated / heads / resync_required" --> Canvas
```

## 3. Transports & Security

| Dimension | Local `stdio` (`mawam mcp`) | Remote `Streamable HTTP` (`POST/GET/DELETE /mcp`) |
| --- | --- | --- |
| **Target Clients** | Local CLI/IDE agents (Claude Code, Cursor, Gemini CLI, Antigravity) | Remote/cloud agents & multi-client Studio sessions |
| **Wire Format** | Newline-delimited JSON-RPC 2.0 over `stdin`/`stdout` (`stderr` for logs) | Single `/mcp` endpoint (`POST` JSON / request-scoped SSE, `GET` SSE notifications) |
| **Authentication** | Implicit local OS-user trust boundary; `--task-id` / `MAWAM_TASK_ID` attaches `TaskID` only; no IdP call | 24-hour encrypted Workspace Bearer token (`mawam_mcp_*`, optional `AllowedProjects`) or authenticated same-origin session cookie; DCR/PRM OAuth discovery endpoints are not enabled |
| **Identity Provider** | No authenticated user identity and no configured IdP dependency; governance mutations require explicit task/evidence admission | Workspace `AuthScope` (user/credential/project scope, delegation depth). Browser/desktop sign-in first authenticates through the configured upstream Nexus OIDC provider (`OIDC_ISSUER`); individual `/mcp` requests use the resulting Workspace session/Bearer credential without an IdP call. Built-in OIDC provider endpoints exist for configured external clients, but `/mcp` does not advertise OAuth PRM discovery |
| **Sandbox Verifier** | None (`project_verify_publish` returns `codegen_only`, never `verified=true`) | Wired to `server.runMCPPublish` (validation/codegen + sandbox build, lint, critical tests with meaningful assertions, browser checks; numerical coverage optional diagnostic) |
| **Cancellation** | `notifications/cancelled` | HTTP response stream close |

## 4. Registered MCP Surface

The server registers **15 resources** (8 static + 7 templates) and **116 tools** when all optional services are wired (**82 core tools** plus **34 GitHub tools** registered conditionally when the GitHub service is configured). Counts are verified by `parity_matrix_test.go` and `server_test.go`; the categorized inventory below is the source of truth for documentation.

### A. MCP Resources (8 Static + 7 Templates)

Agents inspect project structure incrementally instead of pulling raw project JSON blobs:

| Type | URI / Template | Purpose |
| --- | --- | --- |
| Static | `workspace://projects` | Authorized project summaries (`id`, `name`, `kind`, `stackId`, `version`, `updatedAt`) |
| Static | `workspace://governance/policy` | Versioned engineering policy summary (`gov-v3`) and standards applicability |
| Static | `workspace://skills` | Bundled skill metadata catalog |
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
| Template | `workspace://skills/{name}` | One skill document or referenced guide via progressive disclosure |

### B. Semantic MCP Tools (116 Registered: 82 Core + 34 GitHub)

Tools are high-leverage semantic operations with strict `inputSchema`, deterministic `outputSchema`, `ToolAnnotations`, and actionable errors (`pointer`, `detail`, `hint`).

| Domain | Count | Registered Tools | Notes & Safety Annotations |
| --- | --- | --- | --- |
| **1. Project & Governance** | 28 | `project_list`, `project_create`, `project_get_outline`, `project_get_element`, `project_update_settings`, `project_manage_folders`, `project_manage_imports`, `project_delete_element`, `project_delete`, `project_validate`, `project_dependency_graph`, `source_dependency_explain`, `source_dependency_audit`, `source_dependency_diff`, `source_dependency_evidence_submit`, `project_verify_publish`, `project_export_generated_source`, `project_report_submit`, `project_development_status`, `governance_policy`, `governance_delegate_start`, `governance_delegate_status`, `governance_delegate_complete`, `research_fetch`, `research_register_evidence`, `skills_route`, `skills_list`, `skills_get` | Read-only tools set `readOnlyHint: true`; `project_delete` sets `destructiveHint: true`; `governance_delegate_*` enforces single-depth delegation (depth 1 fail-closed in Workspace runtime, advisory/evidence-required in external harnesses); default execution mode is `development_wip` (targeted checks only; full verification/builds run only on explicit owner request in agent-owned compute via `project_export_generated_source` + `project_report_submit` + `project_development_status`; risk-based critical tests replace mandatory coverage percentages), while `project_verify_publish` is a separate explicit `TRUSTED_VERIFIED` publication gate. Dependency tools share the High-Code `projectdeps` service, revision/digest binding, project authorization, and user-approved server-side OSV consent (`consentId` created in the authenticated Workspace dialog; `confirm=true` alone is rejected). |
| **2. Data Layer** | 5 | `data_upsert_entity`, `data_upsert_entity_diagram`, `data_upsert_sql_query`, `data_upsert_structure`, `data_upsert_variable` | Schema/model authoring only (regular & static entities, ERD diagram layouts, standalone SQL queries, structures, site/server/client/session variables). |
| **3. Logic & APIs** | 5 | `logic_upsert_flow`, `logic_mutate_flow`, `logic_upsert_timer`, `api_upsert_exposed_service`, `api_upsert_external_service` | Shared & Screen/Block-owned flows (`ownerId`), incremental flow graph mutations, timers, exposed APIs, and external service definitions. |
| **4. Interface & Visual QA** | 8 | `ui_update_design_tokens`, `ui_upsert_screen`, `ui_upsert_block`, `ui_upsert_component`, `ui_mutate_widget_tree`, `ui_preview_screenshot`, `web_reference_screenshot`, `web_reference_inspect` | Screens, blocks, reusable UI component definitions, widget trees, and pure-Go CDP engine (`mcp_screenshot_cdp.go`) for `fullPage`, `scrollY`, and preloader bypass. |
| **5. Assets & Testing** | 5 | `asset_list`, `asset_upsert_image`, `asset_upsert_model`, `asset_upsert_file`, `tests_upsert_suite` | Organized asset folders and AAA `testSuite` definitions. |

### High-Code Dependency Graph, Audit & Evidence

- **Authority & snapshot**: `internal/projectdeps` reads one immutable committed source revision/tree digest through `sourcefiles.Service.TreeAtRevision`/`ReadRawFile`; HTTP and MCP are thin adapters with existing project ownership/scoped authorization. No host filesystem access, shell command, package install, build, test, or network scan occurs when opening Dependencies in the IDE sidebar or calling read-only graph/diff/explain tools.
- **Adapters**: npm `package.json` + `package-lock.json` v2/v3 or `npm-shrinkwrap.json` (shrinkwrap precedence, workspaces, nested duplicate install paths, aliases, dev/optional/peer scopes, file/git/URL exclusions); Cargo `Cargo.toml` + `Cargo.lock` (duplicate crates with source/version identity, workspace inheritance, ambiguous references diagnosed); Go `go.mod`/`go.work`/`go.sum` declared inventory (checksums supplemental only, never a resolved graph) enhanced by revision-bound agent resolution evidence from `go list -m -json all` + `go mod graph`. Cargo metadata (`cargo metadata --format-version 1 --locked --offline`) is accepted as optional exact-selection evidence. Unsupported lockfiles/ecosystems are reported truthfully, not as empty/clean.
- **OSV boundary**: The authenticated Workspace IDE Dependencies sidebar reviews a paginated complete `GET .../dependencies/audit-preview` (page bounds validated before offset arithmetic; out-of-range/extreme cursors reject with `invalid_cursor`) and creates a server-side consent record via `POST .../dependencies/audit-consents` bound to the actor, project, exact revision/treeDigest/snapshot/evidence identity, root and approved coordinate set (10-minute TTL). `POST .../dependencies/audits` requires that `consentId` plus `confirm=true`; `confirm=true` alone is rejected, coordinates cannot be widened/changed at scan start, and stale/expired/different-actor scope fails closed. Authenticated Streamable HTTP MCP `source_dependency_audit(action="start")` uses the same server-side consent store and authenticated `AuthScope` actor, so it requires the same `consentId` plus `confirm=true`; local stdio `mawam mcp` has no authenticated user identity or shared consent store and fails closed on start with explicit `consent_required`, while read-only `action="status"` reads persisted audits where authorized. Scan admission is atomic singleflight per scope, bounded to 2 concurrent + 4 queued operations with retryable `429 scan_queue_full` backpressure, 30s timeout cleanup, and explicit retry. Only approved exact public coordinates are sent to fixed `https://api.osv.dev/v1/querybatch` and `/v1/vulns/{id}`. Source files, paths, project identifiers and credentials are never sent; private/git/path/unresolved/unknown-source coordinates are excluded and listed. Statuses are `not_scanned`, `scanning`, `completed`, `partial`, `failed`, `stale`, `unsupported`; only completed coverage of the whole resolved scope with no findings shows "No known vulnerabilities".
- **Diff & assurance**: Revision comparison matches instances by root/context + stable location/source excluding version and reports unknown instead of false removals when resolution is partial. Evidence submitted via `source_dependency_evidence_submit` is validated metadata only, stamped `AGENT_REPORTED`, and never elevated to `TRUSTED_VERIFIED` or treated as SBOM/release verification.
- **Limits**: 64 roots, 16 MiB manifest budget, 20k nodes/80k edges, 200 interactive nodes/800 edges per page, 200 list records per page, 4 MiB evidence request, 100 OSV coordinates per batch, at most 2 concurrent scans plus 4 queued operations with retryable `scan_queue_full` backpressure, 30s scan deadline and timeout cleanup, 24h audit TTL cache; bounded path explanation (10 paths/20 hops). Details and remediation workflow: [docs/high-code-dependencies.md](high-code-dependencies.md).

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
| LC-40 | Dependency graph | Yes | Yes | Yes | High-Code Dependencies uses the shared `internal/projectdeps` service with sidebar-only UI presentation (no dedicated workspace tab, graph canvas, list, findings, compare, or inspector view); backend graph, explain, diff, evidence, audit, and MCP APIs remain available. `project_dependency_graph` preserves the Low-Code report shape and returns the normalized High-Code graph; `source_dependency_explain`, `source_dependency_audit`, `source_dependency_diff`, and `source_dependency_evidence_submit` cover paths/impact, explicit opt-in OSV scans, revision diff, and AGENT_REPORTED Go/Cargo evidence. Approved `source_dependency_audit(action="start")` uses authenticated Streamable HTTP MCP identity plus the shared user-approved consent record and singleflight/bounded admission (`scan_queue_full` backpressure); local stdio start fails closed because it has no authenticated user identity/shared consent store, while read-only status reads persisted audits. Focused tests: `internal/projectdeps`, `internal/http`, `internal/mcpserver`, `internal/sandboxd/audit_test.go`. No implicit network scan on graph open; graph inspection is not SBOM/TRUSTED_VERIFIED attestation. |
| LC-41 | Run action and inspect trace | Unverified | No | No | Studio execution trace exists in the client debugger; MCP has no flow runner or trace tool. |
| LC-42 | Pause and resume at breakpoints | No | No | No | No suspended flow execution or breakpoint control is implemented. |
| LC-43 | Step into, over, and out | No | No | No | No execution stepping controls are implemented. |
| LC-44 | Inspect paused variables | No | No | No | No suspended execution context is available. |
| LC-45 | Author automated test suites | Unverified | Yes | Unverified | Publish E2E authors test suites via HTTP; stdio authoring and Studio review are not covered. |
| LC-46 | Publish verification | Yes | Yes | Partial | Studio REST and HTTP MCP share `internal/publish.Service` with immutable snapshots, validation/codegen/build/lint, critical tests with meaningful assertions, security/browser gates, and atomic promotion (`TestStudioAndHTTPMCPPublishParityE2E`); numerical coverage is optional diagnostic metadata. stdio remains strictly `codegen_only`. |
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
| LC-B11 | Connected SSE events include authoritative project/source heads, cursor/epoch, project/version, and resource fingerprints; cross-process stdio writes, model/source/resource watcher catch-up, catalog sync, per-resource outcomes, missed IDE model-head recovery at unchanged source revision, late-mount pending, and frontend reconciliation are covered by `LC-B11_CrossProcessSSELiveSync` plus the #77 focused regressions (`c6d9ef1`). `parseProject` (`apps/src/domain/projects-api.ts`) normalizes `screen`/`block` widget trees via exported `sanitizeWidgets` (`apps/src/domain/migrate.ts`); empty containers without `children` render safely. | The Go E2E drives watcher polls deterministically; measured browser fixture evidence in `docs/realtime-sync.md` is historical and records elapsed times/request counts. |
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
- **Issue #3 current manual-authoring status** (Studio controls only; no screen, widget, binding, or flow definitions were injected through APIs or source). The Studio project definition and visual evidence currently exist only in local `.mawam-data-issue3-fresh-home` and untracked `.evidence-*` files; they are not Git-tracked.

  The visible Studio project contains `Item` (`Sku` Text, `Qty` Integer) and `StockMovement` (`ItemId` Identifier referencing `Item`, `Delta` Integer). Its SQLite schema was applied through the Studio migration preview/journal, and the initial live rows were SKU-001 = 12 and SKU-002 = 25.

| Gate | Current status | Evidence and remaining gap |
| --- | --- | --- |
| B1 — Search/filter | **PASS** | `SearchFilter` → `LoadStock` → `GetStock` → `LoadItems` → `ListItems` applies `Filter.Text` to `Item.List`. In live Chromium Studio Preview against rebuilt `bin/mawam`, searching `SKU-001` filters out `SKU-002`; clicking Clear restores `SKU-001 = 12` and `SKU-002 = 25`. |
| B2 — Edit and save authoring | **PASS** | Fixed `UpsertStructure` (`backend/internal/studio/data_logic_mutations.go`) to preserve `Id` on structures and `useLocalPreviewRuntime` (`apps/src/features/studio/editors/ui/use-preview-runner.ts`) to surface `runFlow` `onResult` failures. Selecting `SKU-001` populates `Edit.Sku = SKU-001`, `Edit.Qty = 12`; changing Qty to `42` and clicking Save updates the UI and SQLite. |
| B3 — SQLite persistence | **PASS** | After saving `SKU-001` as `42` in Studio Preview and performing a full browser reload, reopening Preview shows `SKU-001 = 42` and `SKU-002 = 25`, and `POST /api/v1/projects/inv-verify-48/data` (`list`) confirms live SQLite rows `[["1","SKU-001","42"],["2","SKU-002","25"]]`. |
| B4 — Publish/start | **PARTIAL** | `POST /api/v1/projects/:id/publish` succeeds and `TestVerifyNodeJSUsesNextProductionBuildAndPreview` passes with native `bwrap 0.9.0`. In the isolated temporary `MAWAM_HOME`, `POST /api/v1/toolchains/nodejs/install` returned `503 sandbox_unavailable`, so `/codegen` returned `409 toolchain_not_installed` and `/runtime/start` returned `400 no_published_artifact`. |
| B5 — Full quality & security gates | **PASS** | `gofmt -l backend/` clean, `go vet ./...` pass, `golangci-lint run` v2.16.0 pass (`0 issues` after updating `fasthttp` `VisitAll` → `All()`), `govulncheck ./...` v1.11.0 pass (**0 vulnerabilities** on Go `1.27.5` + `fasthttp v1.70.0` + `edwards25519 v1.1.1` + `klauspost/compress v1.20.2`), `npm run lint --prefix apps` pass, `npm run build --prefix apps && node scripts/sync-webui.mjs` pass, `npm test --prefix apps -- --run` pass (`152` files, `1,194` tests), `npm audit --prefix apps` (`0` vulnerabilities), `git diff --check` pass. |

- **Live Studio UI Round-Trip (HTTP & stdio MCP)**: Edited `w-title` via stdio MCP (`ui_mutate_widget_tree`) and HTTP `PUT`, reloaded the live Chromium Studio UI after each edit, and confirmed updated widget text rendered in Preview while `route: "/stock"`, `handlers.onReady`, `w-row-btn` `in:in-cur` binding, and `act-save-item` edges remained intact.
- **Remaining general MCP capability limits**: `LC-10` (no MCP live-row tool), `LC-42`–`LC-44` (no breakpoint pause, stepping, or paused variable inspection), `LC-46` (HTTP E2E uses a sandbox stub; stdio is strictly `codegen_only`), and `LC-47` (no automatic entity-to-CRUD screen generator).

## 6. Model Consistency & Safety Guarantees

1. **Shared Go Studio Engine (`backend/internal/studio/`)**: Element mutators, ID/reference checks, and invariant validators run in Go so Studio REST calls and MCP tool calls follow the same rules.
2. **Deterministic Auto-Layout**: When MCP creates or updates flow nodes or ERD entities without explicit `(x, y)` coordinates, the Go engine computes layered DAG positions (flows) or spaced grid positions (ERD).
3. **TrueChange Validation Parity**: `parity_validation.go` mirrors frontend `validate.ts` diagnostics (`{ pointer, detail, hint }`) before persistence.
4. **Optimistic Concurrency Control (OCC) + SSE Live Sync**: Every persisted `Project` carries a monotonically increasing `version` (`ETag`). Stale writes return `409 Conflict`, and durable project/source/resource/catalog mutations emit invalidation metadata over the authenticated project and catalog SSE streams. The frontend uses one shared coordinator per project, reconciles from authoritative heads, and preserves dirty drafts/conflicts. See [docs/realtime-sync.md](realtime-sync.md).
5. **Fail-Closed Publish Verification (`LC-B05`)**: `project_verify_publish` is manual-only and reports a structured `checks[]` array (`validation`, `codegen`, `build`, `lint`, `tests`, `coverage`, `browser`; the `coverage` check enforces critical tests with meaningful assertions and reports numerical coverage as diagnostic). Standalone `stdio` has no sandbox verifier attached and always returns `verified=false`, `publishReady=false`, `verificationStatus="codegen_only"` with sandbox checks marked `"unavailable"`.
6. **Human-in-the-Loop Guardrails**: Destructive MCP actions (such as `project_delete`) carry `destructiveHint: true`. Database schema migrations and row mutations remain gated in Studio with server-side SQL generation, preview, and rollback journaling (`AGENTS.md` §6).

## 7. Bundled Agent Skills (`agentskills.io`)

24 canonical skills live under `skills/` and are mirrored into `backend/internal/webui/skills/` for `go:embed` and `skills_route` (`node scripts/sync-webui.mjs` copies the mirror; CI checks parity). See [skills/README.md](../skills/README.md) for the routing table.

| Group | Skills (24 total) |
| --- | --- |
| **Universal / shared** (2) | `engineering-constitution`, `masih-awam-workspace` (+ `references/{data-layer,logic-and-api,interface-design,project-workflow}.md`) |
| **Design, UX, media & craft** (14) | `design-system-tokens`, `anti-ai-slop`, `frontend-design-craft`, `ui-layout-composition`, `ux-copywriting-microcopy`, `ux-usability-flow-architecture`, `data-visualization-dashboards`, `accessibility-responsive-audit`, `visual-qa-self-review`, `svg-design-mastery`, `gsap-motion`, `threejs-3d-scenes`, `remotion-programmatic-video`, `art-direction-image-prompting` |
| **Research, scoping & architecture** (3) | `competitive-research-teardown`, `product-scoping-requirements`, `data-logic-architecture` |
| **High-Code** (5) | `highcode-core`, `highcode-checkout-handoff`, `highcode-languages`, `highcode-media-neutral`, `highcode-verify-before-publish` |

Every task follows the canonical policy surface in `engineering-constitution` (`gov-v3`): focused development checks by default, risk-based critical tests, optional diagnostic numerical coverage, explicit manual publication, and explicit owner-authorized CI/release. `masih-awam-workspace` loads references on demand via `skills_get(name, reference)`.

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
  alt Streamable HTTP (sandbox attached) — explicit user-requested publication only
    A->>Pub: project_verify_publish (validation + codegen + build + lint + critical tests + browser)
    Pub-->>A: verified=true, publishReady=true (when all required checks and meaningful assertions pass)
  else Standalone stdio (no sandbox verifier)
    A->>MCP: project_verify_publish (validation + codegen only)
    MCP-->>A: verified=false, publishReady=false, verificationStatus="codegen_only"
  end
```

Routine development stops before `project_verify_publish`/`source_verify`; it uses focused checks in agent-owned compute and submits `AGENT_REPORTED` evidence. Numerical coverage is optional diagnostic metadata, not a percentage gate.

## 9. Standards & References

- **Model Context Protocol (MCP)**: [modelcontextprotocol.io](https://modelcontextprotocol.io/) (`stdio` & `Streamable HTTP` transports, JSON-RPC 2.0)
- **Official Go MCP SDK**: [github.com/modelcontextprotocol/go-sdk](https://github.com/modelcontextprotocol/go-sdk) (`mcp`, `jsonrpc`, `auth`)
- **MCP Authorization (reference standards)**: OAuth 2.1, RFC 6750 (Bearer), RFC 8707 (Resource Indicators), RFC 9728 (Protected Resource Metadata), OIDC Discovery 1.0. Current Workspace `/mcp` uses Workspace-minted Bearer tokens/session cookies and does not expose DCR/PRM discovery; this interoperability gap is tracked in [standards-traceability.md](standards-traceability.md) §2.
- **Agent Skills Open Standard**: [agentskills.io](https://agentskills.io/) (`SKILL.md` progressive disclosure & `allowed-tools`)
- **Error & Patch Standards**: RFC 9457 (Problem Details for HTTP APIs), RFC 6902 (JSON Patch)
- **Tool Design Guidelines**: Anthropic Engineering — *Writing effective tools for agents* (`inputSchema`, `outputSchema`, `ToolAnnotations`, eval-driven iteration)

## 10. High-Code Source, Execution, Preview, Verify & GitHub Tools

Project, governance, data, logic, UI, asset, and test tools (including governance, research, and skills tools) are listed in Section 4. High-Code adds the following 31 registered tools (all counts verified against `internal/mcpserver/parity_matrix_test.go`):

| Group | Tools |
| --- | --- |
| **Canonical source, checkout, handoff & reports** (12) | `source_list`, `source_read`, `source_search`, `source_apply_changeset`, `source_history`, `source_revert`, `source_checkout`, `source_checkpoint`, `source_handoff_update`, `source_resume`, `source_report_submit`, `source_reports_list` |
| **Toolchain capabilities, sandbox jobs & LSP** (5) | `source_capabilities`, `source_job_start`, `source_job_get`, `source_job_cancel`, `source_lsp_diagnostics` |
| **Preview, annotations, media, artifacts & timeline** (12) | `source_workload_describe`, `source_preview_start`, `source_preview_stop`, `source_preview_status`, `source_annotation_update`, `source_annotations_list`, `source_media_render`, `source_artifacts_list`, `source_artifact_get`, `source_artifact_delete`, `source_timeline_get`, `source_timeline_update` |
| **Explicit verification & publish status** (2) | `source_verify`, `source_publish_status` |

- **Availability boundaries:** `project_verify_publish`/`source_verify` are manual-only explicit publication operations (`TRUSTED_VERIFIED`); standalone stdio `mawam mcp` has no sandbox verifier or artifact registry, so publish checks return `codegen_only`, artifact handlers return unavailable, and `source_artifact_delete`/timeline operations require the HTTP wiring (`.execbroker/artifacts`, `source/.revision.json`). `source_dependency_audit(action="start")` requires authenticated HTTP MCP identity plus a user-approved `consentId`; stdio fails closed with `consent_required`, while read-only status reads persisted audits.
- **Workspace governance boundary:** agent callers (authenticated `mawam_mcp_*` Bearer tokens, delegation leaf tokens, MCP HTTP/stdio, or `X-Mawam-*` agent headers) must satisfy explicit task/research evidence admission; browser cookie sessions without agent headers remain permitted for human Studio draft repair.

### GitHub tools (34, registered only when the GitHub service is configured)

| Access | Tools |
| --- | --- |
| **Read-only** (13) | `github_status`, `github_list_repositories`, `github_list_branches`, `github_list_issues`, `github_get_issue`, `github_list_pull_requests`, `github_get_pull_request`, `github_check_status`, `github_history`, `github_commit_detail`, `github_file_diff`, `github_commit_file_diff`, `github_refresh` |
| **Write / mutation** (21) | `github_link_repository`, `github_import_repository`, `github_ensure_dev_branch`, `github_create_branch`, `github_switch_branch`, `github_stage`, `github_unstage`, `github_commit`, `github_push`, `github_commit_push`, `github_pull`, `github_create_pull_request`, `github_review_pull_request`, `github_create_issue`, `github_update_issue`, `github_close_issue`, `github_reopen_issue`, `github_comment_issue`, `github_edit_issue_comment`, `github_delete_branch`, `github_revert_commit` |

- **GitHub App permissions & consent:** repository `Contents: Read & Write` (snapshots, commits, atomic GraphQL `updateRefs`), `Pull requests: Read & Write`, `Issues: Read & Write`, `Checks: Read-only` (`github_check_status`; never dispatches workflows or `Actions: Write`). Installations must explicitly grant scopes; the server never silently expands permissions. Writes require a single-use `GitHubGrant` bound to actor/project/credential/operation; read payloads from issues/PRs are always tagged `untrustedData: true`.
- **Dev branch & sync recovery:** `github_ensure_dev_branch` derives `dev/<username>` strictly from the authenticated linked GitHub login, reuses or creates it from the authorized base, and reports Low-Code asset-bearing pull limits (`github_non_atomic_assets_pull`). Interrupted branch-switch/revert recovery reports `syncState: "recovery_required"` and requires explicit reconcile confirmation via `/api/v1/projects/:project/github/recovery/reconcile` (with `confirmResolution`/`expectedRemoteHead` for uncertain remote-pending reverts). Never delete `.github-sync-journals/` manually or discard local drafts blindly.
- **Live provider note:** automated tests use an in-process `httptest` GitHub API mock unless a live GitHub App installation is configured.
