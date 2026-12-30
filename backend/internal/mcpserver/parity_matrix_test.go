package mcpserver

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

var expectedMCPTools = []string{
	// 1. Project & Validation (13)
	"project_list",
	"project_create",
	"project_get_outline",
	"project_get_element",
	"project_update_settings",
	"project_manage_folders",
	"project_manage_imports",
	"project_delete_element",
	"project_delete",
	"project_validate",
	"project_dependency_graph",
	"source_dependency_explain",
	"source_dependency_audit",
	"source_dependency_diff",
	"source_dependency_evidence_submit",
	"project_verify_publish",
	"project_export_generated_source",
	"project_report_submit",
	"project_development_status",
	"governance_policy",
	"governance_delegate_start",
	"governance_delegate_status",
	"governance_delegate_complete",
	"research_fetch",
	"research_register_evidence",
	"skills_route",
	"skills_list",
	"skills_get",
	// 2. Data Layer (5)
	"data_upsert_entity",
	"data_upsert_entity_diagram",
	"data_upsert_sql_query",
	"data_upsert_structure",
	"data_upsert_variable",
	// 3. Logic & APIs (5)
	"logic_upsert_flow",
	"logic_mutate_flow",
	"logic_upsert_timer",
	"api_upsert_exposed_service",
	"api_upsert_external_service",
	// 4. Interface & Visual QA (8)
	"ui_update_design_tokens",
	"ui_upsert_screen",
	"ui_upsert_block",
	"ui_upsert_component",
	"ui_mutate_widget_tree",
	"ui_preview_screenshot",
	"web_reference_screenshot",
	"web_reference_inspect",
	// 5. Assets & Testing (5)
	"asset_list",
	"asset_upsert_image",
	"asset_upsert_model",
	"asset_upsert_file",
	"tests_upsert_suite",
	// 6. High-Code Canonical Source, Checkout, Handoff & Reports (12)
	"source_list",
	"source_read",
	"source_search",
	"source_apply_changeset",
	"source_history",
	"source_revert",
	"source_checkout",
	"source_checkpoint",
	"source_handoff_update",
	"source_resume",
	"source_workspace_discover",
	"source_report_submit",
	"source_reports_list",
	// 7. High-Code Toolchain Capabilities, Sandbox Execution & LSP (5)
	"source_capabilities",
	"source_job_start",
	"source_job_get",
	"source_job_cancel",
	"source_makefile_targets",
	"source_lsp_diagnostics",
	// 8. High-Code Workloads, Preview, Annotations, Media, Verify & Publish (9)
	"source_workload_describe",
	"source_preview_start",
	"source_preview_stop",
	"source_preview_status",
	"source_annotation_update",
	"source_annotations_list",
	"source_media_render",
	"source_artifacts_list",
	"source_artifact_get",
	"source_artifact_delete",
	"source_timeline_get",
	"source_timeline_update",
	"source_verify",
	"source_publish_status",
	// 9. GitHub Development & Collaboration Parity (#58 Amendment I) — when GitHub service is wired
	// (Note: registered conditionally when deps.GitHub != nil; baseline connectTestSession leaves GitHub nil)
}

var expectedStaticResources = []string{
	"workspace://projects",
	"workspace://governance/policy",
	"workspace://skills",
	"workspace://catalogs/widgets",
	"workspace://catalogs/patterns",
	"workspace://catalogs/flow-nodes",
	"workspace://catalogs/stacks",
	"workspace://catalogs/expressions",
}

var expectedResourceTemplates = []string{
	"workspace://projects/{id}/outline",
	"workspace://projects/{id}/elements/{elementId}",
	"workspace://projects/{id}/diagnostics",
	"workspace://projects/{id}/components",
	"workspace://projects/{id}/blocks",
	"workspace://projects/{id}/contracts",
	"workspace://skills/{name}",
}

var expectedFlowNodeIDs = []string{
	// 7 service protocol nodes
	"restService",
	"grpcService",
	"mcpService",
	"httpStreamService",
	"websocketService",
	"mqttService",
	"amqpService",
	// 31 explicit core NodeTypes
	"start",
	"end",
	"assign",
	"if",
	"switch",
	"forEach",
	"raiseException",
	"exceptionHandler",
	"runServerAction",
	"runClientAction",
	"runRepositoryAction",
	"entityAction",
	"aggregate",
	"sql",
	"navigate",
	"feedbackMessage",
	"runLater",
	"checkRole",
	"crypto",
	"wait",
	"humanApproval",
	"startWorkflow",
	"triggerEvent",
	"callServiceOperation",
	"callExternalService",
	"jsonSerialize",
	"jsonDeserialize",
	"httpInformational",
	"httpResponse",
	"log",
	"comment",
}

var expectedWidgetPrimitives = []string{
	"container",
	"folder",
	"form",
	"dialog",
	"list",
	"if",
	"text",
	"expression",
	"image",
	"video",
	"svg",
	"icon",
	"button",
	"link",
	"input",
	"blockInstance",
}

var forbiddenLegacyDocTools = []string{
	"db_apply_migration",
	"db_rollback_migration",
}

func TestLCB12ParityMatrixToolsResourcesCatalogsAndDocs(t *testing.T) {
	session := connectTestSession(t, Dependencies{
		Projects:    newMemStore(),
		Events:      studio.NewEventBus(),
		ProjectsDir: t.TempDir(),
		Version:     "test",
	})
	ctx := context.Background()

	// 1. Tools parity (33 registered == explicit manifest).
	toolsRes, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools failed: %v", err)
	}
	gotTools := make([]string, 0, len(toolsRes.Tools))
	for _, tool := range toolsRes.Tools {
		gotTools = append(gotTools, tool.Name)
	}
	sort.Strings(gotTools)

	wantTools := slices.Clone(expectedMCPTools)
	sort.Strings(wantTools)
	if len(gotTools) != len(wantTools) {
		t.Fatalf("expected %d registered MCP tools, got %d: %v", len(wantTools), len(gotTools), gotTools)
	}
	if !slices.Equal(gotTools, wantTools) {
		t.Fatalf("MCP tool parity mismatch:\n  got:  %v\n  want: %v", gotTools, wantTools)
	}

	// 2. Static resources parity (6).
	resList, err := session.ListResources(ctx, nil)
	if err != nil {
		t.Fatalf("ListResources failed: %v", err)
	}
	gotResources := make([]string, 0, len(resList.Resources))
	for _, r := range resList.Resources {
		gotResources = append(gotResources, r.URI)
	}
	sort.Strings(gotResources)
	wantResources := slices.Clone(expectedStaticResources)
	sort.Strings(wantResources)
	if len(gotResources) != len(wantResources) {
		t.Fatalf("expected %d static MCP resources, got %d: %v", len(wantResources), len(gotResources), gotResources)
	}
	if !slices.Equal(gotResources, wantResources) {
		t.Fatalf("static resource parity mismatch:\n  got:  %v\n  want: %v", gotResources, wantResources)
	}

	// 3. Resource templates parity (6).
	tmplList, err := session.ListResourceTemplates(ctx, nil)
	if err != nil {
		t.Fatalf("ListResourceTemplates failed: %v", err)
	}
	gotTemplates := make([]string, 0, len(tmplList.ResourceTemplates))
	for _, tmpl := range tmplList.ResourceTemplates {
		gotTemplates = append(gotTemplates, tmpl.URITemplate)
	}
	sort.Strings(gotTemplates)
	wantTemplates := slices.Clone(expectedResourceTemplates)
	sort.Strings(wantTemplates)
	if len(gotTemplates) != len(wantTemplates) {
		t.Fatalf("expected %d MCP resource templates, got %d: %v", len(wantTemplates), len(gotTemplates), gotTemplates)
	}
	if !slices.Equal(gotTemplates, wantTemplates) {
		t.Fatalf("resource template parity mismatch:\n  got:  %v\n  want: %v", gotTemplates, wantTemplates)
	}

	// 4. Flow node catalog parity (31 core + 7 service = 38 total, no httpRequest).
	flowCatalog := studio.FlowNodeCatalog()
	if len(flowCatalog) != 38 {
		t.Fatalf("expected 38 flow node catalog entries, got %d", len(flowCatalog))
	}
	gotNodeIDs := make([]string, 0, len(flowCatalog))
	serviceCount := 0
	for _, entry := range flowCatalog {
		if entry.ID == "httpRequest" {
			t.Fatalf("flow node catalog must not contain removed legacy ID %q", entry.ID)
		}
		if entry.Category == "Service" {
			serviceCount++
		}
		gotNodeIDs = append(gotNodeIDs, entry.ID)
	}
	if serviceCount != 7 {
		t.Fatalf("expected 7 service protocol flow nodes, got %d", serviceCount)
	}
	sort.Strings(gotNodeIDs)
	wantNodeIDs := slices.Clone(expectedFlowNodeIDs)
	sort.Strings(wantNodeIDs)
	if !slices.Equal(gotNodeIDs, wantNodeIDs) {
		t.Fatalf("flow node catalog parity mismatch:\n  got:  %v\n  want: %v", gotNodeIDs, wantNodeIDs)
	}

	// 5. Widget catalog parity (16 distinct primitives + component aliases).
	widgetCatalog := studio.WidgetCatalog()
	primitiveIDs := make([]string, 0, 16)
	primitiveSet := make(map[string]bool, 16)
	aliasCount := 0
	for _, entry := range widgetCatalog {
		switch entry.Kind {
		case "primitive":
			primitiveIDs = append(primitiveIDs, entry.ID)
			primitiveSet[entry.ID] = true
		case "component_alias":
			aliasCount++
		default:
			t.Fatalf("unexpected widget catalog kind %q for entry %q", entry.Kind, entry.ID)
		}
	}
	if len(primitiveIDs) != 16 {
		t.Fatalf("expected 16 widget primitives, got %d: %v", len(primitiveIDs), primitiveIDs)
	}
	if aliasCount == 0 {
		t.Fatal("expected component_alias entries distinct from widget primitives")
	}
	for _, entry := range widgetCatalog {
		if entry.Kind == "component_alias" && primitiveSet[entry.ID] {
			t.Fatalf("widget catalog entry %q appears as both primitive and component_alias", entry.ID)
		}
	}
	sort.Strings(primitiveIDs)
	wantPrimitives := slices.Clone(expectedWidgetPrimitives)
	sort.Strings(wantPrimitives)
	if !slices.Equal(primitiveIDs, wantPrimitives) {
		t.Fatalf("widget primitive parity mismatch:\n  got:  %v\n  want: %v", primitiveIDs, wantPrimitives)
	}
	for _, entry := range widgetCatalog {
		if entry.ResponsiveSchema == nil || len(entry.ResponsiveSchema.Viewports) != 3 {
			t.Fatalf("widget catalog entry %q missing responsive viewport schema", entry.ID)
		}
	}
	exprCatalog := studio.ExpressionCatalog()
	if len(exprCatalog.Groups) != 5 || len(exprCatalog.Operators) != 13 {
		t.Fatalf("expression catalog mismatch: groups=%d operators=%d (want 5, 13)", len(exprCatalog.Groups), len(exprCatalog.Operators))
	}

	// 6. docs/agent-references/mcp-contracts-and-inventory.md cross-check.
	const docRef = "docs/agent-references/mcp-contracts-and-inventory.md"
	docPath := filepath.Join("..", "..", "..", filepath.FromSlash(docRef))
	docBytes, err := os.ReadFile(docPath)
	if err != nil {
		t.Fatalf("read %s: %v", docRef, err)
	}
	docText := string(docBytes)

	for _, toolName := range gotTools {
		if !strings.Contains(docText, "`"+toolName+"`") {
			t.Errorf("%s is missing registered MCP tool %q", docRef, toolName)
		}
	}
	for _, uri := range gotResources {
		if !strings.Contains(docText, "`"+uri+"`") {
			t.Errorf("%s is missing registered static resource %q", docRef, uri)
		}
	}
	for _, tmpl := range gotTemplates {
		if !strings.Contains(docText, "`"+tmpl+"`") {
			t.Errorf("%s is missing registered resource template %q", docRef, tmpl)
		}
	}
	for _, legacy := range forbiddenLegacyDocTools {
		if strings.Contains(docText, legacy) {
			t.Errorf("%s must not mention nonexistent legacy tool %q", docRef, legacy)
		}
	}
	// The concise human overview must keep its link to the canonical agent reference.
	const overviewRef = "docs/mcp-architecture.md"
	const inventoryLink = "agent-references/mcp-contracts-and-inventory.md"
	overviewPath := filepath.Join("..", "..", "..", filepath.FromSlash(overviewRef))
	overviewBytes, err := os.ReadFile(overviewPath)
	if err != nil {
		t.Fatalf("read %s: %v", overviewRef, err)
	}
	if !strings.Contains(string(overviewBytes), "]("+inventoryLink+")") {
		t.Errorf("%s must link to %s", overviewRef, inventoryLink)
	}
	if info, statErr := os.Stat(filepath.Join(filepath.Dir(overviewPath), filepath.FromSlash(inventoryLink))); statErr != nil || info.IsDir() {
		t.Errorf("%s link target %s does not resolve to a regular file: %v", overviewRef, inventoryLink, statErr)
	}
}
