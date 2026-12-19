# MCP & Agent Skills Architecture

## 1. Overview & Standalone Boundary

Masih Awam Workspace uses a **dual-surface model-driven architecture**:

- **Human Surface**: Visual drag-and-drop Studio SPA (`apps/`) for ERD, backend flow graphs, and React/shadcn screens.
- **Agent Surface**: Native **Model Context Protocol (MCP)** server embedded directly inside the single Go binary (`mawam`) using the official [`github.com/modelcontextprotocol/go-sdk`](https://github.com/modelcontextprotocol/go-sdk).

Both surfaces read and mutate the exact same canonical project model (`domain.Project.Data`) through a shared Go domain engine (`backend/internal/studio/`). AI agents never need brittle browser automation or manual drag-and-drop, yet every MCP mutation produces the exact same validated, auto-laid-out result as Studio UI actions.

> [!IMPORTANT]
> **100% Standalone (Zero Nexus Coupling):** All MCP transports, authentication (local CLI / OIDC), project storage, codegen, migrations, and OS sandboxing run inside `Masih-Awam-Workspace` with zero runtime or auth dependency on `Masih-Awam-Nexus`.

## 2. System Topology

```mermaid
flowchart TB
  subgraph Agents["AI Coding Agents (Claude Code / Cursor / Gemini CLI / Antigravity)"]
    Skill["Agent Skill (SKILL.md + references/)\nPlaybook: SOP, catalogs & safety gates"]
    Client["MCP Client"]
    Skill -. "progressive disclosure" .-> Client
  end

  subgraph Mawam["Single Go Binary: mawam (Standalone, No Nexus)"]
    Stdio["mawam mcp (stdio transport)"]
    HTTP["POST/GET /mcp (Streamable HTTP + OAuth 2.1)"]
    MCPCore["MCP Server Layer (modelcontextprotocol/go-sdk)\nResources + Semantic Tools + Prompts"]
    Studio["Studio Domain Engine (backend/internal/studio/)\nIR Mutators + Validators + Auto-Layout + OCC"]
    Existing["Existing Go Services (server.go)\nCodegen | Migrations | Sandbox Runtime | Tests | DB Explorer | Assets"]
    Store[("Project Store (SQLite / Postgres / MySQL)\ndomain.Project.Data + Version")]
    SSE["Event Bus (SSE: /api/v1/projects/:project/events)"]
  end

  subgraph Browser["Studio Web UI (React + Zustand)"]
    Canvas["Drag-and-Drop Canvas\nERD | Flow Graph | Screen Builder"]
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
| **Cancellation** | `notifications/cancelled` | HTTP response stream close |

## 4. MCP Surface (100% Project Coverage)

### A. MCP Resources (Read-Only, Token-Efficient Context)

Agents inspect project structure incrementally instead of pulling raw multi-megabyte JSON blobs:

| URI | Purpose |
| --- | --- |
| `workspace://projects` | List all projects (`id`, `name`, `kind`, `stackId`, `version`, `updatedAt`) |
| `workspace://projects/{id}/outline` | Folder tree + compact index of all 22 `ElementKind`s in the project |
| `workspace://projects/{id}/elements/{elementId}` | Full definition of a single element (entity, flow, screen, widget tree, test suite) |
| `workspace://catalogs/widgets` | Valid shadcn/ui widget types, allowed children, and property schemas |
| `workspace://catalogs/flow-nodes` | Valid backend/client flow node types, ports, and config schemas |
| `workspace://catalogs/stacks` | Available project kinds, stacks, frameworks, and DB engines |
| `workspace://projects/{id}/diagnostics` | Current validation errors and warnings for the project |

### B. Semantic MCP Tools (1:1 with Studio Drag-and-Drop & Lifecycle)

Following Anthropic's tool design guidelines, tools are **high-leverage semantic operations** (never raw JSON overwrites) with strict `inputSchema` (`additionalProperties: false`, explicit `required` and `enum` fields), deterministic `outputSchema`, `ToolAnnotations` (`readOnlyHint`, `destructiveHint`, `idempotentHint`), and RFC-style actionable errors (`pointer`, `detail`, `hint`).

| Domain | Covered Studio Elements & Features | Semantic Tools | Safety & Annotations |
| --- | --- | --- | --- |
| **1. Project & Workspace** | `Project`, `folders`, `imports`, `serviceImports`, `schemas`, `redis`, `fontStylesheets`, `prototypeCss`, `motionScript` | `project_list`, `project_create`, `project_get_outline`, `project_update_settings`, `project_manage_folders`, `project_manage_imports`, `project_delete` | `project_list` & `project_get_outline`: `readOnlyHint: true`; `project_delete`: `destructiveHint: true` |
| **2. Database & ERD** | `entity` (regular & static), `attributes`, `records`, `sampleRecords`, `entityDiagram`, `sqlQuery`, DB connection & data | `db_upsert_entity`, `db_manage_attributes`, `db_upsert_records`, `db_layout_diagram`, `db_upsert_sql_query`, `db_preview_migration`, `db_apply_migration`, `db_rollback_migration`, `db_execute_query` | `db_apply_migration` & `db_rollback_migration`: `destructiveHint: true` (must preview first) |
| **3. Backend Logic & APIs** | `structure`, `siteProperty`, `serverVariable`, `role`, `repositoryAction`, `serverAction`, `workflow`, `timer`, `exposedService`, `externalService` | `logic_upsert_structure`, `logic_upsert_variable`, `logic_upsert_role`, `logic_upsert_flow`, `logic_patch_flow_nodes`, `logic_upsert_timer`, `api_upsert_exposed_service`, `api_upsert_external_service` | `logic_upsert_flow` & `logic_patch_flow_nodes` run deterministic DAG auto-layout |
| **4. Frontend Canvas & Design** | `screen`, `block`, `uiComponent`, `designTokens`, `clientVariable`, `sessionVariable`, `clientAction`, `asset` | `ui_upsert_screen`, `ui_upsert_block_or_component`, `ui_mutate_widget_tree`, `ui_update_design_tokens`, `ui_upsert_client_action`, `asset_manage` | `ui_mutate_widget_tree` supports `insert`, `move`, `update_props`, `delete` |
| **5. Testing, Build & Runtime** | `testSuite`, codegen, sandbox runtime, 1-click publish, connectors & toolchains | `project_validate`, `test_upsert_suite`, `test_run`, `codegen_run`, `runtime_control`, `project_publish`, `env_list_capabilities` | `project_validate` & `env_list_capabilities`: `readOnlyHint: true` |

## 5. Drag-and-Drop Parity Guarantees

1. **Canonical Go Studio Engine (`backend/internal/studio/`)**: All element mutators, ID/reference checks, and invariant validators run in Go so Studio REST calls and MCP tool calls obey the exact same rules.
2. **Deterministic Auto-Layout**: When MCP creates or updates flow nodes or ERD entities without explicit `(x, y)` coordinates, the Go engine computes layered DAG positions (flows) or spaced grid positions (ERD) so diagrams render cleanly in the browser canvas.
3. **Identical Validation & Self-Correction**: Invalid widget types, circular foreign keys, dangling flow edges, or mismatched parameter types are rejected before persistence with structured `{ pointer, detail, hint }` errors so agents self-correct on the next turn.
4. **Optimistic Concurrency Control (OCC) + SSE Live Sync**:
   - Every persisted `Project` carries a monotonically increasing `version` (`ETag`).
   - Concurrent human + agent edits detect stale writes (`409 Conflict`) and trigger clean re-sync.
   - Successful mutations emit `project.updated` over `GET /api/v1/projects/:project/events` (SSE), updating the open Studio Zustand store in real time.
5. **Human-in-the-Loop Guardrails**: Destructive actions (`db_apply_migration` with drops, `db_rollback_migration`, `project_delete`) carry `destructiveHint: true` and require preview/confirmation gates aligned with `AGENTS.md` §6.

## 6. Companion Agent Skill (`agentskills.io`)

The companion skill teaches any standards-compliant AI agent *how* to operate the Workspace MCP tools using progressive disclosure:

```text
skills/masih-awam-workspace/
├── SKILL.md                      # Frontmatter (name, description, allowed-tools) + end-to-end SOP
└── references/
    └── project-workflow.md       # 5-domain sequence, 22 ElementKinds, & error self-correction loop
```

1. **Discovery**: Agent loads only YAML `name` and `description` (~100 tokens).
2. **Activation**: Agent reads `SKILL.md` when working on a `Masih-Awam-Workspace` project.
3. **Execution**: Agent loads `references/project-workflow.md` on demand for detailed workflow sequences.

## 7. Phased Implementation Roadmap

| Phase | Scope | Key Deliverables |
| --- | --- | --- |
| **Phase 1 — Foundation & Live Sync** | Transport, OCC, SSE, Core Read/Project Tools, Skill Skeleton | `go-sdk` dependency, `mawam mcp` (`stdio`) + `/mcp` (`Streamable HTTP`), `version`/ETag OCC, SSE `/api/v1/projects/:project/events`, MCP Resources, `project_*` & `project_validate` tools, initial `SKILL.md` |
| **Phase 2 — Database & Backend Logic** | Data modeling, migrations, server flows & APIs | `backend/internal/studio/` mutators & DAG auto-layout for `db_*`, `logic_*`, and `api_*` tools |
| **Phase 3 — Frontend Canvas & Design** | Visual UI trees, design tokens, client logic & assets | `ui_*` and `asset_manage` tools validated against shadcn widget catalog |
| **Phase 4 — Build, Test, Runtime & Publish** | Verification & execution loop | `test_upsert_suite`, `test_run`, `codegen_run`, `runtime_control`, `project_publish`, `env_list_capabilities` |
| **Phase 5 — Full Skill & Agent Evals** | Turnkey agent onboarding | Complete `references/` guides, `mawam skill install`, and multi-step agent evals |

## 8. Standards & References

- **Model Context Protocol (MCP)**: [modelcontextprotocol.io](https://modelcontextprotocol.io/) (`stdio` & `Streamable HTTP` transports, JSON-RPC 2.0)
- **Official Go MCP SDK**: [github.com/modelcontextprotocol/go-sdk](https://github.com/modelcontextprotocol/go-sdk) (`mcp`, `jsonrpc`, `auth`)
- **MCP Authorization**: OAuth 2.1, RFC 6750 (Bearer), RFC 8707 (Resource Indicators), RFC 9728 (Protected Resource Metadata), OIDC Discovery 1.0
- **Agent Skills Open Standard**: [agentskills.io](https://agentskills.io/) (`SKILL.md` progressive disclosure & `allowed-tools`)
- **Error & Patch Standards**: RFC 9457 (Problem Details for HTTP APIs), RFC 6902 (JSON Patch)
- **Tool Design Guidelines**: Anthropic Engineering — *Writing effective tools for agents* (`inputSchema`, `outputSchema`, `ToolAnnotations`, eval-driven iteration)
