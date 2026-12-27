package mcpserver

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/governance"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func TestMCPDelegationToolsSingleDepthEnforcement(t *testing.T) {
	gov := governance.NewService(nil)
	deps := Dependencies{
		Projects:    newMemStore(),
		Events:      studio.NewEventBus(),
		ProjectsDir: t.TempDir(),
		Governance:  gov,
		Version:     "test",
	}

	rootCtx := WithAuthScope(context.Background(), AuthScope{
		UserID:       "user-1",
		CredentialID: "mcp:c1",
		TaskID:       "task-del",
	})
	rootClient, rootServer := mcp.NewInMemoryTransports()
	srv := New(deps)
	go func() { _ = srv.Run(rootCtx, rootServer) }()
	c := mcp.NewClient(&mcp.Implementation{Name: "test-root", Version: "1"}, nil)
	rootSess, err := c.Connect(rootCtx, rootClient, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rootSess.Close() }()

	// 1. Root agent starts direct leaf sub-agent (depth 0 -> 1).
	res, err := rootSess.CallTool(rootCtx, &mcp.CallToolParams{
		Name: "governance_delegate_start",
		Arguments: map[string]any{
			"purpose":      "Implement unit tests",
			"allowedPaths": []string{"backend/internal/governance/"},
		},
	})
	if err != nil || res.IsError {
		t.Fatalf("governance_delegate_start failed: err=%v res=%+v", err, res)
	}
	sc := res.StructuredContent.(map[string]any)
	delID, _ := sc["delegationId"].(string)
	if delID == "" || fmt.Sprint(sc["depth"]) != "1" {
		t.Fatalf("unexpected delegation response: %+v", sc)
	}

	// 2. Inspect status from root.
	stRes, err := rootSess.CallTool(rootCtx, &mcp.CallToolParams{
		Name:      "governance_delegate_status",
		Arguments: map[string]any{"taskId": "task-del"},
	})
	if err != nil || stRes.IsError {
		t.Fatalf("governance_delegate_status failed: err=%v", err)
	}
	stSC := stRes.StructuredContent.(map[string]any)
	if fmt.Sprint(stSC["maxDelegationDepth"]) != "1" {
		t.Fatalf("expected maxDelegationDepth=1, got %+v", stSC)
	}

	// 3. Leaf sub-agent context (depth=1, delegationId=delID) CANNOT delegate another agent.
	leafCtx := WithAuthScope(context.Background(), AuthScope{
		UserID:          "user-1",
		CredentialID:    "mcp:c1",
		TaskID:          "task-del",
		DelegationID:    delID,
		DelegationDepth: 1,
	})
	leafClient, leafServer := mcp.NewInMemoryTransports()
	srvLeaf := New(deps)
	go func() { _ = srvLeaf.Run(leafCtx, leafServer) }()
	leafSess, err := c.Connect(leafCtx, leafClient, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = leafSess.Close() }()

	nestedRes, err := leafSess.CallTool(leafCtx, &mcp.CallToolParams{
		Name: "governance_delegate_start",
		Arguments: map[string]any{
			"purpose": "Nested grandchild agent",
		},
	})
	if err == nil && !nestedRes.IsError {
		t.Fatalf("expected nested delegation to fail closed, got %+v", nestedRes)
	}
	if nestedRes != nil && len(nestedRes.Content) > 0 {
		if tc, ok := nestedRes.Content[0].(*mcp.TextContent); ok && !strings.Contains(tc.Text, "nested_delegation_forbidden") {
			t.Fatalf("expected nested_delegation_forbidden, got %q", tc.Text)
		}
	}

	// 4. Root completes leaf delegation.
	compRes, err := rootSess.CallTool(rootCtx, &mcp.CallToolParams{
		Name:      "governance_delegate_complete",
		Arguments: map[string]any{"delegationId": delID},
	})
	if err != nil || compRes.IsError {
		t.Fatalf("governance_delegate_complete failed: err=%v res=%+v", err, compRes)
	}
}
