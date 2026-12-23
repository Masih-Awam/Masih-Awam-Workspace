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

Status legend: **Yes** = supported | **Partial** = limited scope (see note) | **No** = not available on this surface.

| Category | Capability | Studio UI | HTTP MCP (`/mcp`) | stdio MCP (`mawam mcp`) |
| --- | --- | --- | --- | --- |
| **Discovery** | List projects, outlines, elements, diagnostics | Yes | Yes | Yes |
| **Discovery** | Browse catalogs (`widgets`, `patterns`, `flow-nodes`, `stacks`) | Yes | Yes | Yes |
| **Discovery** | Inspect `components`, `blocks`, `contracts`, dependency graph | Yes | Yes | Yes |
| **Mutation** | Create/update/delete projects, folders, imports, settings | Yes | Yes | Yes |
| **Mutation** | Author entities, structures, variables, design tokens | Yes | Yes | Yes |
| **Mutation** | Author/mutate flows, timers, exposed & external services | Yes | Yes | Yes |
| **Mutation** | Author screens, blocks, widget trees, assets, test suites | Yes | Yes | Yes |
| **Mutation** | Browse/edit live DB rows (`LC-10`) | Yes (Data tab) | **No** (gap) | **No** (gap) |
| **Mutation** | Auto-scaffold CRUD from entity (`LC-47`) | **No** (gap) | **No** (gap) | **No** (gap) |
| **Execution** | Capture preview & reference screenshots (CDP) | Yes | Partial (when wired) | **No** (no browser wired) |
| **Execution** | Run action & inspect trace (`LC-41`) | Yes (client debugger) | **No** (gap) | **No** (gap) |
| **Execution** | Breakpoints, step-over/into, paused vars (`LC-42`–`LC-44`) | **No** (gap) | **No** (gap) | **No** (gap) |
| **Verification** | Model validation (`project_validate` / TrueChange) | Yes | Yes | Yes |
| **Verification** | Code generation (`backend` / `frontend` / `fullstack`) | Yes | Yes | Yes |
| **Verification** | Sandbox build, lint, tests, coverage, browser checks | Yes (1-Click Publish) | Yes (when sandbox configured) | **No** (`codegen_only`, checks=`unavailable`) |

### Intentional & Remaining Gaps

| ID | Gap | Rationale |
| --- | --- | --- |
| `LC-10` | Browse/edit live DB rows via MCP | Restricted to the sandbox-mediated Studio Data tab to prevent raw database mutations without interactive human confirmation. |
| `LC-41` | Run action & inspect trace via MCP | Execution trace currently runs in the client-side Studio Debugger only; there is no backend flow runner. |
| `LC-42`–`LC-44` | Interactive breakpoints, stepping, paused variables | Not yet implemented in either Studio or MCP. |
| `LC-47` | Automatic entity-to-CRUD scaffolding | Not yet implemented in either Studio or MCP; only UI pattern/widget action scaffolding exists today. |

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
