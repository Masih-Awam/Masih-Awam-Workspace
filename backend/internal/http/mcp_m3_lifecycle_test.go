package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

func TestMCPTwoAgentLifecycleM3(t *testing.T) {
	dir := t.TempDir()
	projStore, err := store.NewFileProjectStore(dir)
	if err != nil {
		t.Fatalf("NewFileProjectStore: %v", err)
	}
	e := newEnv(t, httpapi.Options{
		Projects:    projStore,
		ProjectsDir: dir,
	})
	e.signedIn()
	sameOrigin := map[string]string{"Origin": issuer}

	// Create target High-Code project (hc-collab) and an out-of-scope High-Code project (hc-other)
	for _, id := range []string{"hc-collab", "hc-other"} {
		body := `{"id":"` + id + `","name":"` + id + `","kind":"general","stackId":"go","authoringMode":"highcode","colorId":"green","elements":[]}`
		if r := e.apiCall(http.MethodPost, "/api/v1/projects", body, sameOrigin); r.StatusCode != http.StatusCreated {
			t.Fatalf("create %s: status %d", id, r.StatusCode)
		}
	}

	ctx := context.Background()
	owner, err := e.svc.Authenticate(ctx, configEmail, configPassword)
	if err != nil {
		t.Fatal(err)
	}
	// Mint two distinct scoped MCP tokens for Agent A and Agent B (both scoped ONLY to hc-collab)
	tokA, err := e.svc.CreateScopedMCPToken(ctx, owner.ID, []string{"hc-collab"})
	if err != nil {
		t.Fatal(err)
	}
	tokB, err := e.svc.CreateScopedMCPToken(ctx, owner.ID, []string{"hc-collab"})
	if err != nil {
		t.Fatal(err)
	}

	callMCPTool := func(token, tool string, args map[string]any) (map[string]any, bool) {
		payload, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"method":  "tools/call",
			"params":  map[string]any{"name": tool, "arguments": args},
		})
		r := e.apiCall(http.MethodPost, "/mcp", string(payload), map[string]string{
			"Accept":        "application/json, text/event-stream",
			"Authorization": "Bearer " + token,
		})
		raw := readBody(r)
		var resp map[string]any
		if err := json.Unmarshal([]byte(raw), &resp); err != nil {
			t.Fatalf("decode MCP response for %s: %v (raw=%s)", tool, err, raw)
		}
		if _, hasErr := resp["error"]; hasErr {
			return resp, true
		}
		res, _ := resp["result"].(map[string]any)
		isErr, _ := res["isError"].(bool)
		sc, _ := res["structuredContent"].(map[string]any)
		return sc, isErr
	}

	// --- AGENT A SESSION ---
	// 1. Progressive skill discovery & mode-aware routing
	skillsList, isErr := callMCPTool(tokA.Token, "skills_list", map[string]any{"authoringMode": "highcode"})
	if isErr || len(skillsList["skills"].([]any)) < 4 {
		t.Fatalf("skills_list failed: isErr=%v res=%+v", isErr, skillsList)
	}
	routed, isErr := callMCPTool(tokA.Token, "skills_route", map[string]any{
		"projectId": "hc-collab",
		"task":      "Build a Go CLI package with unit tests",
	})
	if isErr || routed["authoringMode"] != "highcode" {
		t.Fatalf("skills_route failed: isErr=%v res=%+v", isErr, routed)
	}

	// 2. Agent A checks out revision 1 into disposable working directory workA
	coA, isErr := callMCPTool(tokA.Token, "source_checkout", map[string]any{"projectId": "hc-collab"})
	if isErr || int(coA["revision"].(float64)) != 1 {
		t.Fatalf("Agent A checkout failed: isErr=%v res=%+v", isErr, coA)
	}
	workA := t.TempDir()
	for _, f := range coA["files"].([]any) {
		fm := f.(map[string]any)
		p := filepath.Join(workA, filepath.FromSlash(fm["path"].(string)))
		_ = os.MkdirAll(filepath.Dir(p), 0o750)
		_ = os.WriteFile(p, []byte(fm["content"].(string)), 0o600)
	}

	// 3. Agent A writes a real Go module + test in workA and runs `go test ./...` locally
	goMod := "module example.com/collab\n\ngo 1.22\n"
	mainGo := "package collab\n\nfunc Greet(name string) string { return \"hello \" + name }\n"
	testGo := "package collab\n\nimport \"testing\"\n\nfunc TestGreet(t *testing.T) {\n\tif Greet(\"world\") != \"hello world\" {\n\t\tt.Fatal(\"mismatch\")\n\t}\n}\n"
	_ = os.WriteFile(filepath.Join(workA, "go.mod"), []byte(goMod), 0o600)
	_ = os.WriteFile(filepath.Join(workA, "collab.go"), []byte(mainGo), 0o600)
	_ = os.WriteFile(filepath.Join(workA, "collab_test.go"), []byte(testGo), 0o600)

	cmdA := exec.Command("go", "test", "./...")
	cmdA.Dir = workA
	outA, err := cmdA.CombinedOutput()
	if err != nil {
		t.Fatalf("Agent A local go test failed: %v\n%s", err, string(outA))
	}

	// 4. Agent A checkpoints r1 -> r2 with idempotencyKey and handoff
	cpReqA := map[string]any{
		"projectId":        "hc-collab",
		"idempotencyKey":   "agent-a-cp-1",
		"expectedRevision": 1,
		"message":          "Agent A: add Go package and passing test",
		"ops": []map[string]any{
			{"op": "upsert", "path": "go.mod", "content": goMod},
			{"op": "upsert", "path": "collab.go", "content": mainGo},
			{"op": "upsert", "path": "collab_test.go", "content": testGo},
		},
		"handoff": map[string]any{
			"sessionId": "agent-a-session",
			"goals":     []string{"Implement Greet package"},
			"progress":  "Implemented Greet and TestGreet; go test passed locally",
			"nextSteps": []string{"Add Farewell function"},
		},
	}
	ackA, isErr := callMCPTool(tokA.Token, "source_checkpoint", cpReqA)
	if isErr || int(ackA["committedRevision"].(float64)) != 2 || ackA["replayed"].(bool) {
		t.Fatalf("Agent A checkpoint failed: isErr=%v res=%+v", isErr, ackA)
	}

	// 5. Duplicate checkpoint replay returns replayed=true; conflicting reuse is rejected
	ackReplay, isErr := callMCPTool(tokA.Token, "source_checkpoint", cpReqA)
	if isErr || !ackReplay["replayed"].(bool) || int(ackReplay["committedRevision"].(float64)) != 2 {
		t.Fatalf("expected idempotent replay, got isErr=%v res=%+v", isErr, ackReplay)
	}
	cpConflict := map[string]any{
		"projectId":        "hc-collab",
		"idempotencyKey":   "agent-a-cp-1",
		"expectedRevision": 1,
		"message":          "conflict",
		"ops":              []map[string]any{{"op": "upsert", "path": "collab.go", "content": "conflict"}},
	}
	if _, isErr := callMCPTool(tokA.Token, "source_checkpoint", cpConflict); !isErr {
		t.Fatal("expected conflicting idempotencyKey reuse to be rejected")
	}

	// 6. Agent A submits revision-bound AGENT_REPORTED report for r2
	repA, isErr := callMCPTool(tokA.Token, "source_report_submit", map[string]any{
		"projectId":   "hc-collab",
		"revision":    2,
		"treeDigest":  ackA["treeDigest"],
		"sessionId":   "agent-a-session",
		"environment": "agent-a-local-go",
		"taskName":    "go-test",
		"command":     "go test ./...",
		"status":      "passed",
		"exitCode":    0,
		"summary":     "TestGreet passed",
		"logExcerpt":  string(outA),
	})
	if isErr || repA["provenance"] != "AGENT_REPORTED" || repA["trustedForPublish"].(bool) {
		t.Fatalf("Agent A report failed: isErr=%v res=%+v", isErr, repA)
	}

	// Negative checks: stale write, stale report, excluded path, and out-of-scope project denied
	if _, isErr := callMCPTool(tokA.Token, "source_checkpoint", map[string]any{
		"projectId": "hc-collab", "idempotencyKey": "stale-1", "expectedRevision": 1,
		"message": "stale", "ops": []map[string]any{{"op": "upsert", "path": "x.txt", "content": "x"}},
	}); !isErr {
		t.Fatal("expected stale checkpoint to be rejected")
	}
	if _, isErr := callMCPTool(tokA.Token, "source_report_submit", map[string]any{
		"projectId": "hc-collab", "revision": 1, "taskName": "test", "status": "passed", "summary": "stale",
	}); !isErr {
		t.Fatal("expected stale report at revision 1 to be rejected")
	}
	if _, isErr := callMCPTool(tokA.Token, "source_checkpoint", map[string]any{
		"projectId": "hc-collab", "idempotencyKey": "bad-env", "expectedRevision": 2,
		"message": "secret", "ops": []map[string]any{{"op": "upsert", "path": ".env", "content": "SECRET=1"}},
	}); !isErr {
		t.Fatal("expected .env secret write to be rejected")
	}
	if _, isErr := callMCPTool(tokA.Token, "source_checkout", map[string]any{"projectId": "hc-other"}); !isErr {
		t.Fatal("expected Agent A checkout on hc-other to be denied")
	}

	// --- DESTROY AGENT A WORKING COPY ---
	if err := os.RemoveAll(workA); err != nil {
		t.Fatal(err)
	}

	// --- AGENT B SESSION ---
	// 7. Agent B resumes exact committed source & handoff without Agent A's working copy
	resB, isErr := callMCPTool(tokB.Token, "source_resume", map[string]any{"projectId": "hc-collab"})
	if isErr || int(resB["revision"].(float64)) != 2 {
		t.Fatalf("Agent B resume failed: isErr=%v res=%+v", isErr, resB)
	}
	handoffB := resB["handoff"].(map[string]any)
	if handoffB["progress"] != "Implemented Greet and TestGreet; go test passed locally" {
		t.Fatalf("unexpected handoff on resume: %+v", handoffB)
	}
	capsB := resB["capabilities"].(map[string]any)
	if capsB["sandboxExecution"] == "available" {
		t.Fatalf("sandboxExecution must not be advertised as available in M3: %+v", capsB)
	}

	// 8. Agent B checks out into fresh workB, adds Farewell, runs `go test ./...`, and checkpoints r3
	coB, isErr := callMCPTool(tokB.Token, "source_checkout", map[string]any{"projectId": "hc-collab"})
	if isErr || int(coB["revision"].(float64)) != 2 {
		t.Fatalf("Agent B checkout failed: isErr=%v res=%+v", isErr, coB)
	}
	workB := t.TempDir()
	for _, f := range coB["files"].([]any) {
		fm := f.(map[string]any)
		p := filepath.Join(workB, filepath.FromSlash(fm["path"].(string)))
		_ = os.MkdirAll(filepath.Dir(p), 0o750)
		_ = os.WriteFile(p, []byte(fm["content"].(string)), 0o600)
	}
	updatedGo := mainGo + "\nfunc Farewell(name string) string { return \"bye \" + name }\n"
	updatedTest := testGo + "\nfunc TestFarewell(t *testing.T) {\n\tif Farewell(\"world\") != \"bye world\" {\n\t\tt.Fatal(\"mismatch\")\n\t}\n}\n"
	_ = os.WriteFile(filepath.Join(workB, "collab.go"), []byte(updatedGo), 0o600)
	_ = os.WriteFile(filepath.Join(workB, "collab_test.go"), []byte(updatedTest), 0o600)

	cmdB := exec.Command("go", "test", "./...")
	cmdB.Dir = workB
	if outB, err := cmdB.CombinedOutput(); err != nil {
		t.Fatalf("Agent B local go test failed: %v\n%s", err, string(outB))
	}

	ackB, isErr := callMCPTool(tokB.Token, "source_checkpoint", map[string]any{
		"projectId":        "hc-collab",
		"idempotencyKey":   "agent-b-cp-1",
		"expectedRevision": 2,
		"message":          "Agent B: add Farewell and test",
		"ops": []map[string]any{
			{"op": "upsert", "path": "collab.go", "content": updatedGo},
			{"op": "upsert", "path": "collab_test.go", "content": updatedTest},
		},
	})
	if isErr || int(ackB["committedRevision"].(float64)) != 3 {
		t.Fatalf("Agent B checkpoint failed: isErr=%v res=%+v", isErr, ackB)
	}
	if _, isErr := callMCPTool(tokB.Token, "source_resume", map[string]any{"projectId": "hc-other"}); !isErr {
		t.Fatal("expected Agent B resume on hc-other to be denied")
	}
}
