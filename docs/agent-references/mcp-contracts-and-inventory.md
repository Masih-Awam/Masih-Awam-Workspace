# MCP Contracts, Inventory & Parity Matrix (Agent Reference)

Complete MCP resource/tool inventory, transport-separated parity matrix, LC-B01–LC-B12 engineering findings, and Agent Skills table relocated from `docs/mcp-architecture.md`.

Counts verified by `backend/internal/mcpserver/parity_matrix_test.go` and `server_test.go`: **15 resources** (8 static + 7 templates) and **118 tools** (**84 core** + **34 GitHub**, registered conditionally when the GitHub service is configured).

## 1. MCP Resources (8 Static + 7 Templates)

| Type | URI / Template | Purpose |
| --- | --- | --- |
| Static | `workspace://projects` | Authorized project summaries (`id`, `name`, `kind`, `stackId`, `version`, `updatedAt`) |
| Static | `workspace://governance/policy` | Versioned engineering policy summary (`gov-v3`) and standards applicability |
| Static | `workspace://skills` | Bundled skill metadata catalog |
| Static | `workspace://catalogs/widgets` | Valid shadcn/ui widget types, allowed children, property schemas, responsive viewport schema (`desktop`, `tablet`, `mobile`) |
| Static | `workspace://catalogs/patterns` | Reusable UI pattern templates and scaffold blueprints |
| Static | `workspace://catalogs/flow-nodes` | Valid backend/client flow node types, ports, and config schemas |
| Static | `workspace://catalogs/stacks` | Available project kinds, stacks, frameworks, and DB engines |
| Static | `workspace://catalogs/expressions` | Built-in expression functions (Text, Math, Date and Time, Conversion, Logic) and operators |
| Template | `workspace://projects/{id}/outline` | Folder tree + compact index of project elements |
| Template | `workspace://projects/{id}/elements/{elementId}` | Full definition of a single element |
| Template | `workspace://projects/{id}/diagnostics` | Current validation errors and warnings |
| Template | `workspace://projects/{id}/components` | Reusable UI component definitions |
| Template | `workspace://projects/{id}/blocks` | Reusable layout block definitions |
| Template | `workspace://projects/{id}/contracts` | Exposed/external API contracts and schema summaries |
| Template | `workspace://skills/{name}` | One skill document or referenced guide via progressive disclosure |

## 2. Semantic MCP Tools (84 Core + 34 GitHub)

| Domain | Count | Tools | Key safety / contract notes |
| --- | --- | --- | --- |
| **Project & Governance** | 28 | `project_list`, `project_create`, `project_get_outline`, `project_get_element`, `project_update_settings`, `project_manage_folders`, `project_manage_imports`, `project_delete_element`, `project_delete`, `project_validate`, `project_dependency_graph`, `source_dependency_explain`, `source_dependency_audit`, `source_dependency_diff`, `source_dependency_evidence_submit`, `project_verify_publish`, `project_export_generated_source`, `project_report_submit`, `project_development_status`, `governance_policy`, `governance_delegate_start`, `governance_delegate_status`, `governance_delegate_complete`, `research_fetch`, `research_register_evidence`, `skills_route`, `skills_list`, `skills_get` | `readOnlyHint: true` on reads; `destructiveHint: true` on `project_delete`; single-depth delegation; default `development_wip` mode; `source_dependency_audit(action="start")` requires HTTP MCP `AuthScope` + user-approved `consentId` + `confirm=true` (stdio fails closed with `consent_required`) |
| **Data Layer** | 5 | `data_upsert_entity`, `data_upsert_entity_diagram`, `data_upsert_sql_query`, `data_upsert_structure`, `data_upsert_variable` | Schema/model authoring only |
| **Logic & APIs** | 5 | `logic_upsert_flow`, `logic_mutate_flow`, `logic_upsert_timer`, `api_upsert_exposed_service`, `api_upsert_external_service` | Shared & Screen/Block-owned flows (`ownerId`), incremental mutations, timers, APIs |
| **Interface & Visual QA** | 8 | `ui_update_design_tokens`, `ui_upsert_screen`, `ui_upsert_block`, `ui_upsert_component`, `ui_mutate_widget_tree`, `ui_preview_screenshot`, `web_reference_screenshot`, `web_reference_inspect` | Pure-Go CDP engine (`mcp_screenshot_cdp.go`) for `fullPage`, `scrollY`, preloader bypass |
| **Assets & Testing** | 5 | `asset_list`, `asset_upsert_image`, `asset_upsert_model`, `asset_upsert_file`, `tests_upsert_suite` | Organized asset folders and AAA `testSuite` definitions |
| **High-Code Source & Handoff** | 13 | `source_list`, `source_read`, `source_search`, `source_apply_changeset`, `source_history`, `source_revert`, `source_checkout`, `source_checkpoint`, `source_handoff_update`, `source_resume`, `source_workspace_discover`, `source_report_submit`, `source_reports_list` | Immutable revision commits; OCC `expectedRevision`; revision-bound workspace/instruction discovery |
| **Toolchain, Jobs & LSP** | 6 | `source_capabilities`, `source_job_start`, `source_job_get`, `source_job_cancel`, `source_makefile_targets`, `source_lsp_diagnostics` | Sandbox-isolated execution |
| **Preview, Media, Artifacts & Timeline** | 12 | `source_workload_describe`, `source_preview_start`, `source_preview_stop`, `source_preview_status`, `source_annotation_update`, `source_annotations_list`, `source_media_render`, `source_artifacts_list`, `source_artifact_get`, `source_artifact_delete`, `source_timeline_get`, `source_timeline_update` | Artifact/timeline ops require HTTP wiring (`.execbroker/artifacts`) |
| **Explicit Verification** | 2 | `source_verify`, `source_publish_status` | Manual-only; High-Code fails closed on `trusted_evidence_boundary` |
| **GitHub Read-only** | 13 | `github_status`, `github_list_repositories`, `github_list_branches`, `github_list_issues`, `github_get_issue`, `github_list_pull_requests`, `github_get_pull_request`, `github_check_status`, `github_history`, `github_commit_detail`, `github_file_diff`, `github_commit_file_diff`, `github_refresh` | Registered when GitHub service configured; issue/PR payloads tagged `untrustedData: true` |
| **GitHub Write / Mutation** | 21 | `github_link_repository`, `github_import_repository`, `github_ensure_dev_branch`, `github_create_branch`, `github_switch_branch`, `github_stage`, `github_unstage`, `github_commit`, `github_push`, `github_commit_push`, `github_pull`, `github_create_pull_request`, `github_review_pull_request`, `github_create_issue`, `github_update_issue`, `github_close_issue`, `github_reopen_issue`, `github_comment_issue`, `github_edit_issue_comment`, `github_delete_branch`, `github_revert_commit` | Single-use `GitHubGrant` bound to actor/project/credential/operation; `github_ensure_dev_branch` derives `dev/<username>` |

### Availability & Governance Boundaries

- `project_verify_publish` / `source_verify` are manual-only explicit publication operations (`TRUSTED_VERIFIED`). Standalone stdio `mawam mcp` has no sandbox verifier or artifact registry (`codegen_only`, `verified=false`, `publishReady=false`).
- Agent callers (`mawam_mcp_*` Bearer tokens, delegation leaf tokens, MCP HTTP/stdio, or `X-Mawam-*` headers) must satisfy explicit task/research evidence admission; browser cookie sessions without agent headers remain allowed for human Studio draft repair.
- GitHub App permissions: `Contents: Read & Write`, `Pull requests: Read & Write`, `Issues: Read & Write`, `Checks: Read-only` (never dispatches workflows or `Actions: Write`). Interrupted branch-switch/revert reports `syncState: "recovery_required"` and reconciles via `/api/v1/projects/:project/github/recovery/reconcile`. Never delete `.github-sync-journals/`.

## 3. Transport-Separated Parity Matrix

Legend: **Yes** = repeatable evidence on that surface; **Partial** = path exists but a step is missing/unexercised; **No** = not exposed; **Unverified** = no reliable evidence collected.

| ID | Capability | Studio UI | HTTP MCP | stdio MCP | Evidence / gap |
| --- | --- | --- | --- | --- | --- |
| LC-01 | Entity & table creation | Yes | Yes | Unverified | Studio + HTTP inventory fixture create `Item`, `StockMovement` |
| LC-02 | Attributes & data types | Yes | Yes | Unverified | Text, decimal, integer, identifier, required, entity-ref |
| LC-03 | Static entities & sample records | Partial | Yes | Unverified | Live row added in Studio; HTTP `sampleRecords` exercised |
| LC-04 | Entity diagrams | Unverified | Yes | Yes | `LC-04_EntityDiagramRoundTrip` |
| LC-05 | Structures & DTOs | Unverified | Partial | Partial | MCP tests + HTTP fixture setup; no stdio round trip |
| LC-06 | Client/server/session variables | Unverified | Partial | Partial | SDK tests only |
| LC-07 | Visual Aggregate | Unverified | Partial | Partial | Catalog published; guided UI untested |
| LC-08 | Join, filter, sort, metrics | Unverified | Partial | Partial | Generic properties only |
| LC-09 | SQL editor | Unverified | Yes | Yes | `LC-09_SqlQueryRoundTrip` |
| LC-10 | Browse/edit live rows | Yes | No | No | No MCP live-row tool |
| LC-11 | Flow canvas | Unverified | Yes | Yes | `LC-B09_B10` |
| LC-12 | Connect & disconnect | Unverified | Yes | Yes | `LC-B09_B10_IncrementalFlowMutations` |
| LC-13 | If, Switch, For Each | Unverified | Partial | Partial | E2E covers `if` only |
| LC-14 | Assign | Unverified | Partial | Partial | Catalogued only |
| LC-15 | Server Action | Unverified | Yes | Partial | HTTP creates `SaveItem`; stdio edits graph |
| LC-16 | Client Action | Unverified | Yes | Partial | HTTP creates screen actions |
| LC-17 | Inputs, outputs, locals | Unverified | Partial | Partial | SDK omission/clear tests |
| LC-18 | Exceptions | Unverified | Yes | Partial | HTTP covers `raiseException` |
| LC-19 | Role check | Unverified | Partial | Partial | Catalogued only |
| LC-20 | Timers | Unverified | Partial | Partial | SDK coverage |
| LC-21 | Workflow & human approval | Unverified | Partial | Partial | Catalogued only |
| LC-22 | Consume external API | Unverified | Partial | Partial | SDK ClientSession upsert only |
| LC-23 | Expose REST API | Unverified | Partial | Partial | SDK tests only |
| LC-24 | JSON serialization/parsing | Unverified | Partial | Partial | Catalogued only |
| LC-25 | Screens & routes | Unverified | Yes | Yes | `LC-B01_PartialScreenRename` |
| LC-26 | Reusable blocks | Unverified | Yes | Yes | `LC-B02_BlockRenameAndSingleHandlerClear` |
| LC-27 | Widget insertion & movement | Unverified | Yes | Yes | `TestStudioWidgetAndActionRoundTripE2E` |
| LC-28 | Style inspector | Unverified | Partial | Partial | SDK patch/clear coverage |
| LC-29 | Responsive layouts | Unverified | Yes | Yes | `LC-29_ResponsiveViewportSchemaDiscovery` |
| LC-30 | Data binding | Unverified | Partial | Partial | Generic bindings only |
| LC-31 | Button to Client Action | Unverified | Yes | Yes | Both transports bind `OnSaveClick` |
| LC-32 | Screen lifecycle | Unverified | Yes | Partial | HTTP saves lifecycle handlers |
| LC-33 | Block events & parameters | Unverified | Partial | Partial | Contract tested; cross-transport open |
| LC-34 | Forms, lists, conditional rendering | Unverified | Yes | Partial | HTTP fixture creates form/list |
| LC-35 | Reusable UI components | Unverified | Yes | Yes | `LC-35_UIComponentRoundTrip` |
| LC-36 | Theme & design tokens | Unverified | Partial | Partial | Registered; no transport parity assertion |
| LC-37 | Screen templates | Unverified | Partial | Partial | Pattern insertion exists |
| LC-38 | Expression editor | Unverified | Yes | Yes | `LC-38_ExpressionCatalogDiscovery` |
| LC-39 | Diagnostics | Unverified | Yes | Yes | `LC-B06_ValidationRejectionAndDraftBlock` |
| LC-40 | Dependency graph | Yes | Yes | Yes | Sidebar-only High-Code UI; shared `internal/projectdeps`; HTTP start needs `consentId` |
| LC-41 | Run action & inspect trace | Unverified | No | No | Studio client debugger only |
| LC-42 | Pause/resume breakpoints | No | No | No | Not implemented |
| LC-43 | Step into/over/out | No | No | No | Not implemented |
| LC-44 | Inspect paused variables | No | No | No | Not implemented |
| LC-45 | Author automated test suites | Unverified | Yes | Unverified | HTTP publish E2E |
| LC-46 | Publish verification | Yes | Yes | Partial | Shared `internal/publish.Service`; stdio strictly `codegen_only` |
| LC-47 | Generate CRUD screens from entity | No | No | No | Not implemented |

## 4. Engineering Findings LC-B01–LC-B12

| ID | Evidence | Limitation |
| --- | --- | --- |
| LC-B01 | `LC-B01_PartialScreenRename` | UI stale-tab check separate |
| LC-B02 | `LC-B02_BlockRenameAndSingleHandlerClear` | Browser mount interaction not run |
| LC-B03 | `LC-B03_StaleHTTPPutConflict` (`409` on stale `If-Match`) | Verified in Chromium |
| LC-B04 | `LC-B04_ConcurrentCrossProcessRace` | None in tested FileProjectStore path |
| LC-B05 | `publish_tool_test.go`, `studio_mcp_publish_e2e_test.go` | HTTP E2E uses sandbox stub |
| LC-B06 | `TestValidateProjectIdentifierRefCases`, `TestIdentifierRefValidationParityAndPublishBlockE2E` | Rejects `entityRef` (`invalid_entity_reference_type`) & padded refs (`dangling_entity_ref`); missing `refEntityId` blocks publish |
| LC-B07 | `LC-B07_B08_CatalogDiscovery` | Guided Aggregate E2E open |
| LC-B08 | Widget discovery via stdio E2E | Pattern/nesting matrix incomplete |
| LC-B09 | `LC-B09_B10_IncrementalFlowMutations` | None in tested path |
| LC-B10 | `TestMCPFlowGraphErrorsKeepTargetedPointer` | Additional negative cases in unit tests |
| LC-B11 | `LC-B11_CrossProcessSSELiveSync` + #77 regressions (`c6d9ef1`) | Historical fixture measurements in `realtime-sync-contracts.md` |
| LC-B12 | `TestGoCatalogMatchesSharedTypeScriptRegistryManifest`, `catalog-registry-parity.test.ts` | Curated fixture requires dual-owner updates |

## 5. Inventory CRUD Authoring Status (Issue #3)

Local Studio project (untracked `.mawam-data-issue3-fresh-home`) with `Item` (`Sku`, `Qty`) and `StockMovement` (`ItemId`, `Delta`).

| Gate | Status | Summary |
| --- | --- | --- |
| B1 — Search/filter | PASS | Verified in Chromium Studio Preview (`SKU-001` filter & clear) |
| B2 — Edit/save authoring | PASS | Structure `Id` + `runFlow` error fixes; save updates UI & SQLite |
| B3 — SQLite persistence | PASS | Reload persisted `SKU-001 = 42`, `SKU-002 = 25` |
| B4 — Publish/start | PARTIAL | `bwrap 0.9.0` test passes; isolated temp home lacked Node toolchain (`503 sandbox_unavailable`) |
| B5 — Full quality gates | PASS | Go + `apps/` checks clean (historical snapshot: 152 files / 1,194 tests, 0 vulns) |

## 6. Model Consistency & Safety Invariants

1. Shared Go Studio engine (`backend/internal/studio/`) for REST & MCP.
2. Deterministic auto-layout (DAG flows, grid ERD).
3. TrueChange validation parity (`parity_validation.go` mirrors `validate.ts`).
4. Optimistic concurrency (`version` / `ETag`, `409 Conflict`) + invalidation SSE.
5. Fail-closed publish verification (`LC-B05`); stdio returns `codegen_only`.
6. Human-in-the-loop guardrails (`destructiveHint: true`, Studio-gated SQL migrations).

## 7. Bundled Agent Skills (24 Canonical, `agentskills.io`)

Mirrored to `backend/internal/webui/skills/` via `node scripts/sync-webui.mjs`. See [`skills/README.md`](../../skills/README.md).

| Group | Skills |
| --- | --- |
| **Universal / shared (2)** | `engineering-constitution`, `masih-awam-workspace` (+ `references/{data-layer,logic-and-api,interface-design,project-workflow}.md`) |
| **Design, UX, media & craft (14)** | `design-system-tokens`, `anti-ai-slop`, `frontend-design-craft`, `ui-layout-composition`, `ux-copywriting-microcopy`, `ux-usability-flow-architecture`, `data-visualization-dashboards`, `accessibility-responsive-audit`, `visual-qa-self-review`, `svg-design-mastery`, `gsap-motion`, `threejs-3d-scenes`, `remotion-programmatic-video`, `art-direction-image-prompting` |
| **Research, scoping & architecture (3)** | `competitive-research-teardown`, `product-scoping-requirements`, `data-logic-architecture` |
| **High-Code (5)** | `highcode-core`, `highcode-checkout-handoff`, `highcode-languages`, `highcode-media-neutral`, `highcode-verify-before-publish` |

## 8. Repeatable Focused Checks

```sh
cd backend && go test -count=1 -run='TestStudioWidgetAndActionRoundTripE2E|TestIdentifierRefValidationParityAndPublishBlockE2E|TestStudioMCPInventoryParityE2E|TestStudioMCPCatalogAndValidationParityE2E|TestMCPVerifyPublishAcrossRealHTTPAndStdioTransportsE2E' ./test
cd backend && go test -count=1 ./internal/studio ./internal/mcpserver
npm test --prefix apps -- --run test/domain/catalog-registry-parity.test.ts test/domain/widgets.test.ts test/features/studio/navigator-remote-sync.test.tsx
```

Standards: [modelcontextprotocol.io](https://modelcontextprotocol.io/), [go-sdk](https://github.com/modelcontextprotocol/go-sdk), [agentskills.io](https://agentskills.io/), RFC 9457, RFC 6902. OAuth 2.1/PRM/DCR gap tracked in [`../standards-traceability.md`](../standards-traceability.md) §2.
