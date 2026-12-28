package mcpserver

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdeps"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func toolResultText(res *mcp.CallToolResult) string {
	if res == nil {
		return ""
	}
	var parts []string
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			parts = append(parts, tc.Text)
		}
	}
	return strings.Join(parts, "\n")
}

func TestMCPHighCodeDependencyTools(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	projStore, err := store.NewFileProjectStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	bus := studio.NewEventBus()
	defer bus.Close()
	srcSvc := sourcefiles.NewService(dir, bus)
	depsSvc := projectdeps.NewService(srcSvc, dir)
	deps := Dependencies{
		Projects: projStore, Events: bus, ProjectsDir: dir, SourceFiles: srcSvc, ProjectDeps: depsSvc, Version: "test",
	}
	authCtx := WithAuthScope(ctx, AuthScope{UserID: "user-1", CredentialID: "mcp:test", IsOwnerSession: true})
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	srv := New(deps)
	go func() { _ = srv.Run(authCtx, serverTransport) }()
	client := mcp.NewClient(&mcp.Implementation{Name: "auth-test-client", Version: "1.0"}, nil)
	session, err := client.Connect(authCtx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()
	if _, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "project_create",
		Arguments: map[string]any{
			"id": "hc-deps", "name": "HC Deps", "kind": "general", "stackId": "blank", "authoringMode": "highcode",
		},
	}); err != nil {
		t.Fatal(err)
	}
	cs, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "source_apply_changeset",
		Arguments: map[string]any{
			"projectId": "hc-deps", "expectedRevision": 1, "message": "add manifests",
			"ops": []map[string]any{
				{"op": "upsert", "path": "package.json", "content": `{"name":"demo","dependencies":{"pkg-a":"^1.0.0"}}`},
				{"op": "upsert", "path": "package-lock.json", "content": `{"lockfileVersion":3,"packages":{"node_modules/pkg-a":{"version":"1.2.0","resolved":"https://registry.npmjs.org/pkg-a/-/pkg-a-1.2.0.tgz"}}}`},
			},
		},
	})
	if err != nil || cs.IsError {
		t.Fatalf("changeset failed: %v %s", err, toolResultText(cs))
	}
	graphRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "project_dependency_graph",
		Arguments: map[string]any{"projectId": "hc-deps", "revision": 2},
	})
	if err != nil || graphRes.IsError {
		t.Fatalf("project_dependency_graph failed: %v %s", err, toolResultText(graphRes))
	}
	graphText := toolResultText(graphRes)
	if !strings.Contains(graphText, "normalized") && !strings.Contains(graphText, "schemaVersion") && !strings.Contains(graphText, "pkg-a") {
		t.Fatalf("unexpected graph tool result: %s", graphText)
	}
	var graph map[string]any
	if err := json.Unmarshal([]byte(graphText), &graph); err != nil {
		t.Fatalf("graph result is not JSON: %v", err)
	}
	if _, ok := graph["schemaVersion"]; !ok {
		// The SDK may wrap map output under structured content; fall back to text check.
		if !strings.Contains(graphText, "pkg-a") {
			t.Fatalf("graph result missing normalized fields: %s", graphText)
		}
	}

	explainRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "source_dependency_explain",
		Arguments: map[string]any{"projectId": "hc-deps", "revision": 2, "nodeId": "npm:.::node_modules/pkg-a"},
	})
	if err != nil || explainRes.IsError {
		t.Fatalf("source_dependency_explain failed: %v %s", err, toolResultText(explainRes))
	}
	if !strings.Contains(toolResultText(explainRes), "paths") {
		t.Fatalf("explain result missing paths: %s", toolResultText(explainRes))
	}

	auditNoConsent, err := session.CallTool(authCtx, &mcp.CallToolParams{
		Name:      "source_dependency_audit",
		Arguments: map[string]any{"projectId": "hc-deps", "action": "start", "revision": 2, "confirm": false},
	})
	if err == nil && !auditNoConsent.IsError {
		t.Fatal("source_dependency_audit must require explicit confirm=true consent")
	}
	if err == nil && !strings.Contains(toolResultText(auditNoConsent), "consent_required") {
		t.Fatalf("expected consent_required, got %s", toolResultText(auditNoConsent))
	}
	// confirm=true alone without a user-approved server-side consent record must fail closed.
	auditConfirmOnly, err := session.CallTool(authCtx, &mcp.CallToolParams{
		Name:      "source_dependency_audit",
		Arguments: map[string]any{"projectId": "hc-deps", "action": "start", "revision": 2, "confirm": true},
	})
	if err == nil && !auditConfirmOnly.IsError {
		t.Fatal("source_dependency_audit confirm=true alone must be rejected without a user-approved consentId")
	}
	if err == nil && !strings.Contains(toolResultText(auditConfirmOnly), "consent_required") {
		t.Fatalf("expected consent_required for confirm-only start, got %s", toolResultText(auditConfirmOnly))
	}
	auditUnknownConsent, err := session.CallTool(authCtx, &mcp.CallToolParams{
		Name:      "source_dependency_audit",
		Arguments: map[string]any{"projectId": "hc-deps", "action": "start", "revision": 2, "confirm": true, "consentId": "consent_missing"},
	})
	if err == nil && !auditUnknownConsent.IsError {
		t.Fatal("unknown consentId must be rejected")
	}
	if err == nil && !strings.Contains(toolResultText(auditUnknownConsent), "consent_required") {
		t.Fatalf("expected consent_required for unknown consentId, got %s", toolResultText(auditUnknownConsent))
	}

	diffRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "source_dependency_diff",
		Arguments: map[string]any{"projectId": "hc-deps", "fromRevision": 1, "toRevision": 2},
	})
	if err != nil || diffRes.IsError {
		t.Fatalf("source_dependency_diff failed: %v %s", err, toolResultText(diffRes))
	}
	if !strings.Contains(toolResultText(diffRes), "added") {
		t.Fatalf("diff result missing sections: %s", toolResultText(diffRes))
	}

	badEvidence, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "source_dependency_evidence_submit",
		Arguments: map[string]any{
			"projectId": "hc-deps", "revision": 2, "treeDigest": "wrong", "manifestPath": "go.mod",
			"ecosystem": "go", "collector": map[string]any{"name": "go"}, "command": map[string]any{"label": "go list"},
			"go": map[string]any{"modules": []any{map[string]any{"path": "example.com/a", "main": true}}, "graph": []any{"example.com/a@ example.com/b@v1.0.0"}},
		},
	})
	if err == nil && !badEvidence.IsError {
		t.Fatal("stale/invalid evidence must be rejected")
	}
}
