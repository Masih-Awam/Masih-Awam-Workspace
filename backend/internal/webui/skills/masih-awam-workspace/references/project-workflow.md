# Workspace Project Workflow Reference

## 1. End-to-End Execution Sequence

```mermaid
flowchart LR
  Inspect["1. Inspect\noutline / components / blocks"] --> Tokens["2. Design Tokens\nui_update_design_tokens"]
  Tokens --> DB["3. Data\nEntities, Structures, Variables"]
  DB --> Logic["4. Logic & APIs\nFlows, Exposed Services"]
  Logic --> UI["5. Interface\nBlocks, Screens, Bindings"]
  UI --> Verify["6. Validate\nproject_validate (publishing is explicit/manual only)"]
```

## 2. Coverage Matrix (22 Studio Element Kinds)

| Domain | `ElementKind` Values | Primary MCP Tools |
| --- | --- | --- |
| **Database & ERD** | `entity`, `entityDiagram`, `sqlQuery` | `db_upsert_entity`, `db_manage_attributes`, `db_upsert_records`, `db_layout_diagram`, `db_upsert_sql_query`, `db_preview_migration`, `db_apply_migration`, `db_rollback_migration`, `db_execute_query` |
| **Backend Logic & APIs** | `structure`, `siteProperty`, `serverVariable`, `role`, `repositoryAction`, `serverAction`, `workflow`, `timer`, `exposedService`, `externalService` | `logic_upsert_structure`, `logic_upsert_variable`, `logic_upsert_role`, `logic_upsert_flow`, `logic_patch_flow_nodes`, `logic_upsert_timer`, `api_upsert_exposed_service`, `api_upsert_external_service` |
| **Frontend Canvas & Design** | `screen`, `block`, `uiComponent`, `designTokens`, `clientVariable`, `sessionVariable`, `clientAction`, `asset` | `ui_upsert_screen`, `ui_upsert_block_or_component`, `ui_mutate_widget_tree`, `ui_update_design_tokens`, `ui_upsert_client_action`, `asset_manage` |
| **Testing & Verification** | `testSuite` | `project_validate`, `test_upsert_suite`, `test_run`, `codegen_run`, `runtime_control`, `project_verify_publish` (manual-only, user-requested) |

## 3. Error Self-Correction Loop

1. Read `workspace://catalogs/widgets`, `workspace://catalogs/flow-nodes`, or `workspace://catalogs/stacks` whenever unsure of valid IDs or property schemas.
2. Submit the semantic tool call with explicit `expectedVersion` when updating an existing project.
3. On `409 Conflict`, re-read `workspace://projects/{id}/outline` to get the latest `version`, merge your intended change, and retry.
4. On `422` domain validation error, inspect `pointer`, `detail`, and `hint`, fix the invalid node/widget/attribute, and re-run `project_validate`.
