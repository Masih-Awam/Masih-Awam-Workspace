# Workspace Project Workflow Reference

## 1. End-to-End Execution Sequence

```mermaid
flowchart LR
  Inspect["1. Inspect\noutline / components / blocks / contracts"] --> Tokens["2. Design Tokens\nui_update_design_tokens"]
  Tokens --> DB["3. Data\nEntities, Structures, Variables"]
  DB --> Logic["4. Logic & APIs\nFlows, Services, Timers"]
  Logic --> UI["5. Interface\nBlocks, Components, Screens, Bindings"]
  UI --> Verify["6. Validate + Screenshot QA\nproject_validate + ui_preview_screenshot (publishing is manual-only)"]
```

## 2. Element Kind Coverage Matrix (22 Studio Element Kinds)

| Domain | `ElementKind` values | Primary MCP tools |
| --- | --- | --- |
| **Database & ERD** | `entity`, `entityDiagram`, `sqlQuery` | `data_upsert_entity`, `data_upsert_entity_diagram`, `data_upsert_sql_query`, `project_manage_imports`, `project_manage_folders` |
| **Schemas & Variables** | `structure`, `siteProperty`, `serverVariable`, `clientVariable`, `sessionVariable` | `data_upsert_structure`, `data_upsert_variable` |
| **Logic & APIs** | `repositoryAction`, `serverAction`, `clientAction`, `workflow`, `exposedService`, `externalService`, `timer`, `role` | `logic_upsert_flow`, `logic_mutate_flow`, `logic_upsert_timer`, `api_upsert_exposed_service`, `api_upsert_external_service`; `role` is managed in Studio (no dedicated MCP upsert tool) |
| **Interface & Design** | `designTokens`, `screen`, `block`, `uiComponent`, `asset` | `ui_update_design_tokens`, `ui_upsert_screen`, `ui_upsert_block`, `ui_upsert_component`, `ui_mutate_widget_tree`, `asset_list`, `asset_upsert_image`, `asset_upsert_model`, `asset_upsert_file` |
| **Testing & Verification** | `testSuite` | `tests_upsert_suite`, `project_validate`, `project_export_generated_source`, `project_report_submit`, `project_development_status`, `project_verify_publish` (explicit user-requested publication only) |

High-Code projects use the canonical source tools (`source_list`, `source_read`, `source_search`, `source_checkout`, `source_checkpoint`, `source_apply_changeset`, `source_history`, `source_revert`, `source_report_submit`, `source_verify`, etc.) instead of Low-Code element mutators.

## 3. Error Self-Correction Loop

1. Read `workspace://catalogs/widgets`, `workspace://catalogs/flow-nodes`, or `workspace://catalogs/stacks` whenever unsure of valid IDs or property schemas.
2. Submit the semantic tool call with explicit `expectedVersion` when updating an existing project.
3. On `409 Conflict`, re-read `workspace://projects/{id}/outline` for the latest `version`, merge your intended change, and retry.
4. On `422` domain validation error, inspect `pointer`, `detail`, and `hint`, fix the invalid node/widget/attribute, and re-run `project_validate`.
