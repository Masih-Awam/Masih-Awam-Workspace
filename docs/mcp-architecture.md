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
| **1. Project & Validation** | `Project`, `folders`, `imports`, `serviceImports`, `schemas`, `redis`, `fontStylesheets`, `prototypeCss`, `motionScript`, dependency graph, 1-Click Publish gate | `project_list`, `project_create`, `project_get_outline`, `project_get_element`, `project_delete_element`, `project_update_settings`, `project_manage_folders`, `project_manage_imports`, `project_delete`, `project_validate`, `project_dependency_graph`, `project_verify_publish`, `skills_route` | `project_list`, `project_get_outline`, `project_get_element`, `project_validate`, `project_dependency_graph`: `readOnlyHint: true`; `project_delete`: `destructiveHint: true` |
| **2. Data Layer** | `entity` (regular & static), `attributes`, `records`, `structure` (`data`/`logic`/`repository`), `siteProperty`, `serverVariable`, `clientVariable`, `sessionVariable` | `data_upsert_entity`, `data_upsert_structure`, `data_upsert_variable` | Enforces `Data => Logic => Interface` & schema/data separation |
| **3. Logic & APIs** | `repositoryAction`, `serverAction`, `clientAction` (shared & Screen/Block-owned via `ownerId`), `workflow`, `exposedService` | `logic_upsert_flow`, `api_upsert_exposed_service` | Deterministic DAG auto-layout + OutSystems `ownerId` parameter scoping |
| **4. Interface & Visual QA** | `designTokens` (6 presets + light/dark), `block`, `screen`, widget trees (`video`, `svg`, `dialog`, `if`, `in:<param>`), CDP screenshots & live URL inspection | `ui_update_design_tokens`, `ui_upsert_block`, `ui_upsert_screen`, `ui_mutate_widget_tree`, `ui_preview_screenshot`, `web_reference_inspect`, `web_reference_screenshot` | Pure-Go CDP engine (`mcp_screenshot_cdp.go`) for `fullPage`, `scrollY`, & preloader bypass |
| **5. Assets & Testing** | Organized `Assets` folders (`Images`, `Vectors`, `Models`, `Scripts`, `Styles`), AAA `testSuite`s | `asset_list`, `asset_upsert_image`, `asset_upsert_model`, `asset_upsert_file`, `tests_upsert_suite` | `tests_upsert_suite` + `project_verify_publish` enforce >90% coverage & 0 vulnerabilities |

## 5. Drag-and-Drop Parity Guarantees

1. **Canonical Go Studio Engine (`backend/internal/studio/`)**: All element mutators, ID/reference checks, and invariant validators run in Go so Studio REST calls and MCP tool calls obey the exact same rules.
2. **Deterministic Auto-Layout**: When MCP creates or updates flow nodes or ERD entities without explicit `(x, y)` coordinates, the Go engine computes layered DAG positions (flows) or spaced grid positions (ERD) so diagrams render cleanly in the browser canvas.
3. **Identical Validation & TrueChange Parity**: `backend/internal/studio/parity_validation.go` mirrors `apps/src/domain/validate.ts` (including OutSystems Reactive Web scoping rules: `screen_missing_parameters`, `screen_missing_owned_actions`, `widget_calls_shared_action_directly`, `action_no_parameters`, `transient_state_in_client_variable`). Invalid widget types, circular foreign keys, dangling flow edges, or mismatched parameter types return structured `{ pointer, detail, hint }` diagnostics so agents self-correct before publishing.
4. **Optimistic Concurrency Control (OCC) + SSE Live Sync**:
   - Every persisted `Project` carries a monotonically increasing `version` (`ETag`).
   - Concurrent human + agent edits detect stale writes (`409 Conflict`) and trigger clean re-sync.
   - Successful mutations emit `project.updated` over `GET /api/v1/projects/:project/events` (SSE), updating the open Studio Zustand store in real time.
5. **Human-in-the-Loop Guardrails**: Destructive actions (`db_apply_migration` with drops, `db_rollback_migration`, `project_delete`) carry `destructiveHint: true` and require preview/confirmation gates aligned with `AGENTS.md` §6.

## 6. Bundled Agent Skills (`agentskills.io`)

Bundled skills live under `backend/internal/webui/skills/` (embedded in `mawam` and routed via `skills_route`) and teach standards-compliant AI agents how to operate the Workspace MCP tools using progressive disclosure:

```text
backend/internal/webui/skills/
├── masih-awam-workspace/         # End-to-end SOP, OutSystems scoping & 1-Click Publish gate
│   ├── SKILL.md
│   └── references/               # data-layer.md, logic-and-api.md, interface-design.md, project-workflow.md
├── data-logic-architecture/      # Strict Data -> Logic -> Interface & AAA test coverage (>90%)
├── visual-qa-self-review/        # Pre-delivery 2-pass visual diff & validation checklist
├── design-system-tokens/         # 6 style presets & WCAG/APCA contrast
└── art-direction-image-prompting/# Asset reuse, photography & 3D/SVG art direction
```

## 7. Implemented Verification & Visual Inspection

- **Pure-Go CDP Visual Engine (`backend/internal/http/mcp_screenshot_cdp.go`)**: Powers `web_reference_inspect`, `web_reference_screenshot`, and `ui_preview_screenshot` with `fullPage` iframe expansion, `scrollY` capture, preloader/overlay dismissal, and async media readiness.
- **1-Click Publish Gate (`project_verify_publish`)**: Runs codegen, Biome format/lint, TypeScript typecheck, Vitest unit/runtime tests (including Screen/Block-owned `clientAction`s with `owner.locals` isolation in `headless.ts`), dependency vulnerability audit, and >90% measured target/node/branch/assertion coverage.

## 8. Standards & References

- **Model Context Protocol (MCP)**: [modelcontextprotocol.io](https://modelcontextprotocol.io/) (`stdio` & `Streamable HTTP` transports, JSON-RPC 2.0)
- **Official Go MCP SDK**: [github.com/modelcontextprotocol/go-sdk](https://github.com/modelcontextprotocol/go-sdk) (`mcp`, `jsonrpc`, `auth`)
- **MCP Authorization**: OAuth 2.1, RFC 6750 (Bearer), RFC 8707 (Resource Indicators), RFC 9728 (Protected Resource Metadata), OIDC Discovery 1.0
- **Agent Skills Open Standard**: [agentskills.io](https://agentskills.io/) (`SKILL.md` progressive disclosure & `allowed-tools`)
- **Error & Patch Standards**: RFC 9457 (Problem Details for HTTP APIs), RFC 6902 (JSON Patch)
- **Tool Design Guidelines**: Anthropic Engineering — *Writing effective tools for agents* (`inputSchema`, `outputSchema`, `ToolAnnotations`, eval-driven iteration)
