package httpapi_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/governance"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

func TestMCPTwoAgentLifecycleM3(t *testing.T) {
	dir := t.TempDir()
	projStore, err := store.NewFileProjectStore(dir)
	if err != nil {
		t.Fatalf("NewFileProjectStore: %v", err)
	}
	docSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("Go 1.27 official module & testing documentation."))
	}))
	defer docSrv.Close()

	e := newEnv(t, httpapi.Options{
		Projects:    projStore,
		ProjectsDir: dir,
		Governance:  governance.NewService(&governance.ResearchFetcher{AllowTestHost: true}),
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
		taskHdr := "agent-a-task"
		if token == tokB.Token {
			taskHdr = "agent-b-task"
		}
		r := e.apiCall(http.MethodPost, "/mcp", string(payload), map[string]string{
			"Accept":          "application/json, text/event-stream",
			"Authorization":   "Bearer " + token,
			"X-Mawam-Task-Id": taskHdr,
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
	// Checkpoint before live research MUST fail closed.
	if _, isErr := callMCPTool(tokA.Token, "source_checkpoint", cpReqA); !isErr {
		t.Fatal("expected Agent A checkpoint without live research to be blocked")
	}
	fetchA, isErr := callMCPTool(tokA.Token, "research_fetch", map[string]any{
		"taskId": "agent-a-task",
		"url":    docSrv.URL + "/go",
	})
	if isErr {
		t.Fatalf("Agent A research_fetch failed: %+v", fetchA)
	}
	if _, isErr := callMCPTool(tokA.Token, "research_register_evidence", map[string]any{
		"taskId":          "agent-a-task",
		"projectId":       "hc-collab",
		"authoringMode":   "highcode",
		"baseRevision":    "1",
		"retrievalIds":    []string{fetchA["retrievalId"].(string)},
		"versionSection":  "Go 1.27",
		"relevance":       "Go module & testing reference",
		"decisionSummary": "Implement Greet package with unit test",
	}); isErr {
		t.Fatal("Agent A research_register_evidence failed")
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
	envStr := fmt.Sprintf("%s/%s %s", runtime.GOOS, runtime.GOARCH, runtime.Version())
	repA, isErr := callMCPTool(tokA.Token, "source_report_submit", map[string]any{
		"projectId":   "hc-collab",
		"revision":    2,
		"treeDigest":  ackA["treeDigest"],
		"sessionId":   "agent-a-session",
		"environment": envStr,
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
	if resB["handoffStatus"] != "current" || resB["handoffStale"].(bool) {
		t.Fatalf("expected coherent current handoff on resume, got status=%v stale=%v", resB["handoffStatus"], resB["handoffStale"])
	}
	handoffB := resB["handoff"].(map[string]any)
	if handoffB["progress"] != "Implemented Greet and TestGreet; go test passed locally" {
		t.Fatalf("unexpected handoff on resume: %+v", handoffB)
	}
	capsB := resB["capabilities"].(map[string]any)
	if capsB["sandboxExecution"] == "available" {
		t.Fatalf("sandboxExecution must not be advertised as available in M3: %+v", capsB)
	}

	// 8. Agent B checks out into fresh workB, verifies SHA-256 digests, reads/edits actual checked-out files, runs `go test ./...`, and checkpoints r3
	coB, isErr := callMCPTool(tokB.Token, "source_checkout", map[string]any{"projectId": "hc-collab"})
	if isErr || int(coB["revision"].(float64)) != 2 {
		t.Fatalf("Agent B checkout failed: isErr=%v res=%+v", isErr, coB)
	}
	workB := t.TempDir()
	baseDigestsB := make(map[string]string)
	for _, f := range coB["files"].([]any) {
		fm := f.(map[string]any)
		relPath := fm["path"].(string)
		rawBytes := []byte(fm["content"].(string))
		sum := sha256.Sum256(rawBytes)
		gotSHA := hex.EncodeToString(sum[:])
		if gotSHA != fm["sha256"].(string) {
			t.Fatalf("checkout SHA-256 mismatch for %s: got %s want %s", relPath, gotSHA, fm["sha256"])
		}
		baseDigestsB[relPath] = gotSHA
		p := filepath.Join(workB, filepath.FromSlash(relPath))
		_ = os.MkdirAll(filepath.Dir(p), 0o750)
		_ = os.WriteFile(p, rawBytes, 0o600)
	}

	// Read actual checked-out files from workB (not from Agent A's in-memory strings).
	checkedOutGo, err := os.ReadFile(filepath.Join(workB, "collab.go"))
	if err != nil {
		t.Fatalf("read checked-out collab.go: %v", err)
	}
	checkedOutTest, err := os.ReadFile(filepath.Join(workB, "collab_test.go"))
	if err != nil {
		t.Fatalf("read checked-out collab_test.go: %v", err)
	}
	updatedGo := string(checkedOutGo) + "\nfunc Farewell(name string) string { return \"bye \" + name }\n"
	updatedTest := string(checkedOutTest) + "\nfunc TestFarewell(t *testing.T) {\n\tif Farewell(\"world\") != \"bye world\" {\n\t\tt.Fatal(\"mismatch\")\n\t}\n}\n"
	_ = os.WriteFile(filepath.Join(workB, "collab.go"), []byte(updatedGo), 0o600)
	_ = os.WriteFile(filepath.Join(workB, "collab_test.go"), []byte(updatedTest), 0o600)

	cmdB := exec.Command("go", "test", "./...")
	cmdB.Dir = workB
	if outB, err := cmdB.CombinedOutput(); err != nil {
		t.Fatalf("Agent B local go test failed: %v\n%s", err, string(outB))
	}

	editedGoBytes, err := os.ReadFile(filepath.Join(workB, "collab.go"))
	if err != nil {
		t.Fatal(err)
	}
	editedTestBytes, err := os.ReadFile(filepath.Join(workB, "collab_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	fetchB, isErr := callMCPTool(tokB.Token, "research_fetch", map[string]any{
		"taskId": "agent-b-task",
		"url":    docSrv.URL + "/go",
	})
	if isErr {
		t.Fatalf("Agent B research_fetch failed: %+v", fetchB)
	}
	if _, isErr := callMCPTool(tokB.Token, "research_register_evidence", map[string]any{
		"taskId":          "agent-b-task",
		"projectId":       "hc-collab",
		"authoringMode":   "highcode",
		"baseRevision":    "2",
		"retrievalIds":    []string{fetchB["retrievalId"].(string)},
		"versionSection":  "Go 1.27",
		"relevance":       "Go module & testing reference",
		"decisionSummary": "Add Farewell function and unit test",
	}); isErr {
		t.Fatal("Agent B research_register_evidence failed")
	}
	ackB, isErr := callMCPTool(tokB.Token, "source_checkpoint", map[string]any{
		"projectId":        "hc-collab",
		"idempotencyKey":   "agent-b-cp-1",
		"expectedRevision": 2,
		"expectedBaseDigests": map[string]string{
			"collab.go":      baseDigestsB["collab.go"],
			"collab_test.go": baseDigestsB["collab_test.go"],
		},
		"message": "Agent B: add Farewell and test",
		"ops": []map[string]any{
			{"op": "upsert", "path": "collab.go", "content": string(editedGoBytes)},
			{"op": "upsert", "path": "collab_test.go", "content": string(editedTestBytes)},
		},
	})
	if isErr || int(ackB["committedRevision"].(float64)) != 3 {
		t.Fatalf("Agent B checkpoint failed: isErr=%v res=%+v", isErr, ackB)
	}

	// Resume before updating handoff must flag stale handoff (r2 vs r3).
	resStale, isErr := callMCPTool(tokB.Token, "source_resume", map[string]any{"projectId": "hc-collab"})
	if isErr || resStale["handoffStatus"] != "stale" || !resStale["handoffStale"].(bool) {
		t.Fatalf("expected stale handoff after r3 commit without handoff update, got %+v", resStale)
	}

	// Update handoff bound to r3 treeDigest; stale digest must fail, exact digest must succeed.
	if _, isErr := callMCPTool(tokB.Token, "source_handoff_update", map[string]any{
		"projectId":          "hc-collab",
		"expectedRevision":   2,
		"expectedTreeDigest": ackA["treeDigest"],
		"progress":           "stale update",
	}); !isErr {
		t.Fatal("expected stale source_handoff_update to be rejected")
	}
	if _, isErr := callMCPTool(tokB.Token, "source_handoff_update", map[string]any{
		"projectId":          "hc-collab",
		"expectedRevision":   3,
		"expectedTreeDigest": ackB["treeDigest"],
		"sessionId":          "agent-b-session",
		"progress":           "Added Farewell and TestFarewell at r3",
	}); isErr {
		t.Fatal("expected exact revision-bound source_handoff_update to succeed")
	}
	resCurrent, isErr := callMCPTool(tokB.Token, "source_resume", map[string]any{"projectId": "hc-collab"})
	if isErr || resCurrent["handoffStatus"] != "current" || resCurrent["handoffStale"].(bool) {
		t.Fatalf("expected current handoff after r3 handoff update, got %+v", resCurrent)
	}
	if _, isErr := callMCPTool(tokB.Token, "source_resume", map[string]any{"projectId": "hc-other"}); !isErr {
		t.Fatal("expected Agent B resume on hc-other to be denied")
	}
}
