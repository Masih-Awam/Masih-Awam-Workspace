package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/governance"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/skills"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

func TestGovernanceRESTEntryPointsAndHumanDraftRepair(t *testing.T) {
	docSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("Authoritative Go & React official documentation."))
	}))
	defer docSrv.Close()

	dir := t.TempDir()
	projStore, err := store.NewFileProjectStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	e := newEnv(t, httpapi.Options{
		Projects:    projStore,
		ProjectsDir: dir,
		Governance:  governance.NewService(&governance.ResearchFetcher{AllowTestHost: true}),
	})
	e.signedIn()
	sameOrigin := map[string]string{"Origin": issuer}

	// 1. Legitimate human owner session (no agent headers) can create & repair drafts without lockout.
	lcBody := `{"id":"human-lc","name":"Human LC","kind":"frontend","stackId":"react","authoringMode":"lowcode","colorId":"blue","elements":[]}`
	if r := e.apiCall(http.MethodPost, "/api/v1/projects", lcBody, sameOrigin); r.StatusCode != http.StatusCreated {
		t.Fatalf("human create lowcode failed: %d %s", r.StatusCode, readBody(r))
	}
	lcSave := `{"id":"human-lc","name":"Human LC Updated","kind":"frontend","stackId":"react","authoringMode":"lowcode","colorId":"blue","elements":[]}`
	if r := e.apiCall(http.MethodPut, "/api/v1/projects/human-lc", lcSave, sameOrigin); r.StatusCode != http.StatusOK {
		t.Fatalf("human save lowcode draft repair failed: %d %s", r.StatusCode, readBody(r))
	}

	// 2. Agent-controlled REST requests (X-Mawam-Agent: true / X-Mawam-Task-Id) are BLOCKED (428) without live research.
	agentHeaders := map[string]string{
		"Origin":          issuer,
		"X-Mawam-Agent":   "true",
		"X-Mawam-Task-Id": "rest-task-1",
	}
	hcBody := `{"id":"agent-hc","name":"Agent HC","kind":"general","stackId":"go","authoringMode":"highcode","colorId":"green","elements":[]}`
	if r := e.apiCall(http.MethodPost, "/api/v1/projects", hcBody, agentHeaders); r.StatusCode != http.StatusPreconditionRequired {
		t.Fatalf("expected 428 on agent REST project create without research, got %d: %s", r.StatusCode, readBody(r))
	}

	// 3. Register live research via REST -> create High-Code project -> apply changeset -> verify!
	fetchPayload, _ := json.Marshal(map[string]any{"taskId": "rest-task-1", "url": docSrv.URL + "/docs"})
	fResp := e.apiCall(http.MethodPost, "/api/v1/governance/research/fetch", string(fetchPayload), sameOrigin)
	if fResp.StatusCode != http.StatusOK {
		t.Fatalf("REST research fetch failed: %d %s", fResp.StatusCode, readBody(fResp))
	}
	var fetchOut struct {
		RetrievalID string `json:"retrievalId"`
	}
	_ = json.Unmarshal([]byte(readBody(fResp)), &fetchOut)

	evPayload, _ := json.Marshal(map[string]any{
		"taskId":          "rest-task-1",
		"creationIntent":  "agent-hc",
		"authoringMode":   "highcode",
		"retrievalIds":    []string{fetchOut.RetrievalID},
		"versionSection":  "Go 1.27",
		"relevance":       "Official Go module reference",
		"decisionSummary": "Initialize High-Code Go project",
	})
	eResp := e.apiCall(http.MethodPost, "/api/v1/governance/research/evidence", string(evPayload), sameOrigin)
	if eResp.StatusCode != http.StatusCreated {
		t.Fatalf("REST research evidence failed: %d %s", eResp.StatusCode, readBody(eResp))
	}

	if r := e.apiCall(http.MethodPost, "/api/v1/projects", hcBody, agentHeaders); r.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 on agent REST project create after research, got %d: %s", r.StatusCode, readBody(r))
	}

	// Cross-task isolation on REST: another taskId cannot mutate agent-hc!
	otherTaskHeaders := map[string]string{
		"Origin":          issuer,
		"X-Mawam-Agent":   "true",
		"X-Mawam-Task-Id": "rest-task-other",
	}
	csBody := `{"expectedRevision":1,"message":"test","ops":[{"op":"upsert","path":"README.md","content":"# hi\n"}]}`
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/agent-hc/files/changeset", csBody, otherTaskHeaders); r.StatusCode != http.StatusPreconditionRequired {
		t.Fatalf("expected 428 cross-task rejection on REST changeset, got %d: %s", r.StatusCode, readBody(r))
	}

	// Same taskId succeeds and rebinds revision 1 -> 2!
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/agent-hc/files/changeset", csBody, agentHeaders); r.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on admitted REST changeset, got %d: %s", r.StatusCode, readBody(r))
	}

	// Low-Code agent publish & High-Code agent verify/publish without research are blocked (428).
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/human-lc/codegen", "{}", otherTaskHeaders); r.StatusCode != http.StatusPreconditionRequired {
		t.Fatalf("expected 428 on agent Low-Code publish without research, got %d: %s", r.StatusCode, readBody(r))
	}
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/agent-hc/ide/verify", "{}", otherTaskHeaders); r.StatusCode != http.StatusPreconditionRequired {
		t.Fatalf("expected 428 on agent High-Code verify without research, got %d: %s", r.StatusCode, readBody(r))
	}

	// Missing explicit task/evidence header on agent REST request is blocked (428), even when active task exists.
	noTaskAgentHeaders := map[string]string{
		"Origin":        issuer,
		"X-Mawam-Agent": "true",
	}
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/agent-hc/files/changeset", csBody, noTaskAgentHeaders); r.StatusCode != http.StatusPreconditionRequired {
		t.Fatalf("expected 428 when agent REST request omits task/evidence ID, got %d: %s", r.StatusCode, readBody(r))
	}

	// Same-account separate session isolation: a second session cookie for the same owner CANNOT reuse session A's evidence!
	sameTaskDiffCookie := map[string]string{
		"Origin":          issuer,
		"X-Mawam-Agent":   "true",
		"X-Mawam-Task-Id": "rest-task-1",
		"Cookie":          "mawam_session=different-session-token-for-same-user",
	}
	reqDiffCookie := httptest.NewRequest(http.MethodPost, "/api/v1/projects/agent-hc/files/changeset", strings.NewReader(csBody))
	for k, v := range sameTaskDiffCookie {
		reqDiffCookie.Header.Set(k, v)
	}
	reqDiffCookie.Header.Set("Content-Type", "application/json")
	if respDiff, err := e.app.Test(reqDiffCookie, -1); err != nil {
		t.Fatal(err)
	} else {
		_ = respDiff.Body.Close()
		if respDiff.StatusCode != http.StatusUnauthorized && respDiff.StatusCode != http.StatusPreconditionRequired {
			t.Fatalf("expected 401/428 for separate session cookie, got %d", respDiff.StatusCode)
		}
	}
}

func TestExternalClientSkillInstallAndActivationE2E(t *testing.T) {
	e := newEnv(t, httpapi.Options{})
	e.signedIn()

	// 1. External client fetches manifest + bundle, verifies SHA-256, and atomically installs into local dir.
	listResp := e.apiCall(http.MethodGet, "/api/v1/skills", "", nil)
	var manifest struct {
		BundleDigest string `json:"bundleDigest"`
	}
	_ = json.Unmarshal([]byte(readBody(listResp)), &manifest)

	bundleResp := e.apiCall(http.MethodGet, "/api/v1/skills/bundle.tar.gz", "", nil)
	bundleBytes := []byte(readBody(bundleResp))
	if bundleResp.Header.Get("X-Bundle-SHA256") != manifest.BundleDigest {
		t.Fatalf("bundle digest header mismatch")
	}

	clientDir := t.TempDir()
	res, err := skills.InstallBundle(bundleBytes, manifest.BundleDigest, clientDir)
	if err != nil {
		t.Fatalf("InstallBundle: %v", err)
	}
	if _, err := os.Stat(filepath.Join(clientDir, "engineering-constitution", "SKILL.md")); err != nil {
		t.Fatalf("installed client missing engineering-constitution: %v", err)
	}
	if _, err := os.Stat(filepath.Join(clientDir, "masih-awam-workspace", "references", "project-workflow.md")); err != nil {
		t.Fatalf("installed client missing reference file: %v", err)
	}
	if len(res.Installed) < 24 {
		t.Fatalf("expected >= 24 installed skill files, got %d", len(res.Installed))
	}

	// 2. External client authenticates to /mcp with Bearer token and activates lazy skills.
	tokResp := e.apiCall(http.MethodPost, "/api/v1/mcp/token", "{}", nil)
	var tokOut struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal([]byte(readBody(tokResp)), &tokOut)

	callMCP := func(tool string, args map[string]any) map[string]any {
		payload, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"method":  "tools/call",
			"params":  map[string]any{"name": tool, "arguments": args},
		})
		r := e.apiCall(http.MethodPost, "/mcp", string(payload), map[string]string{
			"Accept":        "application/json, text/event-stream",
			"Authorization": "Bearer " + tokOut.Token,
		})
		var out map[string]any
		_ = json.Unmarshal([]byte(readBody(r)), &out)
		resMap, _ := out["result"].(map[string]any)
		sc, _ := resMap["structuredContent"].(map[string]any)
		return sc
	}

	pol := callMCP("governance_policy", map[string]any{})
	if pol["policyVersion"] != governance.PolicyVersion {
		t.Fatalf("unexpected governance_policy: %+v", pol)
	}
	route := callMCP("skills_route", map[string]any{"task": "Build ERP analytics dashboard", "authoringMode": "lowcode"})
	if int(route["count"].(float64)) == 0 {
		t.Fatalf("expected routed skills for dashboard: %+v", route)
	}
	loaded := callMCP("skills_get", map[string]any{"name": "data-visualization-dashboards"})
	if loaded["name"] != "data-visualization-dashboards" {
		t.Fatalf("skills_get failed: %+v", loaded)
	}
}

func TestGovernanceRESTBearerTokenIdentityBinding(t *testing.T) {
	docSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("Authoritative Go REST documentation."))
	}))
	defer docSrv.Close()

	dir := t.TempDir()
	projStore, err := store.NewFileProjectStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	e := newEnv(t, httpapi.Options{
		Projects:    projStore,
		ProjectsDir: dir,
		Governance:  governance.NewService(&governance.ResearchFetcher{AllowTestHost: true}),
	})
	e.signedIn()

	tokResp := e.apiCall(http.MethodPost, "/api/v1/mcp/token", "{}", nil)
	var tokOut struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal([]byte(readBody(tokResp)), &tokOut)

	bearerNoTask := map[string]string{"Origin": issuer, "Authorization": "Bearer " + tokOut.Token}
	hcBody := `{"id":"bearer-hc","name":"Bearer HC","kind":"general","stackId":"go","authoringMode":"highcode","colorId":"green","elements":[]}`
	if r := e.apiCall(http.MethodPost, "/api/v1/projects", hcBody, bearerNoTask); r.StatusCode != http.StatusPreconditionRequired {
		t.Fatalf("expected 428 on Bearer REST create without task header, got %d: %s", r.StatusCode, readBody(r))
	}

	bearerTask := map[string]string{
		"Origin":          issuer,
		"Authorization":   "Bearer " + tokOut.Token,
		"X-Mawam-Task-Id": "bearer-task-1",
	}
	fetchPayload, _ := json.Marshal(map[string]any{"taskId": "bearer-task-1", "url": docSrv.URL + "/docs"})
	fResp := e.apiCall(http.MethodPost, "/api/v1/governance/research/fetch", string(fetchPayload), bearerTask)
	if fResp.StatusCode != http.StatusOK {
		t.Fatalf("Bearer REST research fetch failed: %d %s", fResp.StatusCode, readBody(fResp))
	}
	var fetchOut struct {
		RetrievalID string `json:"retrievalId"`
	}
	_ = json.Unmarshal([]byte(readBody(fResp)), &fetchOut)

	evPayload, _ := json.Marshal(map[string]any{
		"taskId":          "bearer-task-1",
		"creationIntent":  "bearer-hc",
		"authoringMode":   "highcode",
		"retrievalIds":    []string{fetchOut.RetrievalID},
		"versionSection":  "Go 1.27",
		"relevance":       "Official Go module reference",
		"decisionSummary": "Bearer REST identity binding test",
	})
	if eResp := e.apiCall(http.MethodPost, "/api/v1/governance/research/evidence", string(evPayload), bearerTask); eResp.StatusCode != http.StatusCreated {
		t.Fatalf("Bearer REST research evidence failed: %d %s", eResp.StatusCode, readBody(eResp))
	}

	if r := e.apiCall(http.MethodPost, "/api/v1/projects", hcBody, bearerTask); r.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 on Bearer REST project create, got %d: %s", r.StatusCode, readBody(r))
	}
	cs1 := `{"expectedRevision":1,"message":"step1","ops":[{"op":"upsert","path":"README.md","content":"# step1\n"}]}`
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/bearer-hc/files/changeset", cs1, bearerTask); r.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on Bearer REST changeset 1, got %d: %s", r.StatusCode, readBody(r))
	}
	cs2 := `{"expectedRevision":2,"message":"step2","ops":[{"op":"upsert","path":"README.md","content":"# step2\n"}]}`
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/bearer-hc/files/changeset", cs2, bearerTask); r.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on Bearer REST changeset 2 after rebind, got %d: %s", r.StatusCode, readBody(r))
	}
}

func TestMCPHTTPDelegationHeaderFailClosed(t *testing.T) {
	gov := governance.NewService(nil)
	e := newEnv(t, httpapi.Options{Governance: gov})
	e.signedIn()

	tokResp := e.apiCall(http.MethodPost, "/api/v1/mcp/token", "{}", nil)
	var tokOut struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal([]byte(readBody(tokResp)), &tokOut)

	callMCPWithHeaders := func(tool string, args map[string]any, extra map[string]string) (*http.Response, map[string]any) {
		payload, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"method":  "tools/call",
			"params":  map[string]any{"name": tool, "arguments": args},
		})
		headers := map[string]string{
			"Accept":          "application/json, text/event-stream",
			"Authorization":   "Bearer " + tokOut.Token,
			"X-Mawam-Task-Id": "http-del-task",
		}
		for k, v := range extra {
			headers[k] = v
		}
		r := e.apiCall(http.MethodPost, "/mcp", string(payload), headers)
		var out map[string]any
		_ = json.Unmarshal([]byte(readBody(r)), &out)
		return r, out
	}

	// 1. Forged delegation depth without server-issued ID fails closed (403).
	r1, _ := callMCPWithHeaders("governance_delegate_status", map[string]any{}, map[string]string{"X-Mawam-Delegation-Depth": "1"})
	if r1.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for forged X-Mawam-Delegation-Depth without ID, got %d", r1.StatusCode)
	}

	// 2. Unknown delegation ID fails closed (403).
	r2, _ := callMCPWithHeaders("governance_delegate_status", map[string]any{}, map[string]string{"X-Mawam-Delegation-Id": "del-unknown"})
	if r2.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for unknown X-Mawam-Delegation-Id, got %d", r2.StatusCode)
	}

	// 3. Start valid depth-1 delegation, then attempt nested delegation with X-Mawam-Delegation-Id -> rejected!
	r3, out3 := callMCPWithHeaders("governance_delegate_start", map[string]any{"purpose": "leaf worker"}, nil)
	if r3.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 starting delegation, got %d: %+v", r3.StatusCode, out3)
	}
	resMap, _ := out3["result"].(map[string]any)
	sc, _ := resMap["structuredContent"].(map[string]any)
	delID, _ := sc["delegationId"].(string)
	if delID == "" {
		t.Fatalf("missing delegationId: %+v", out3)
	}

	r4, out4 := callMCPWithHeaders("governance_delegate_start", map[string]any{"purpose": "nested"}, map[string]string{"X-Mawam-Delegation-Id": delID})
	if r4.StatusCode != http.StatusOK {
		t.Fatalf("expected JSON-RPC tool error response, got HTTP %d", r4.StatusCode)
	}
	res4, _ := out4["result"].(map[string]any)
	if isErr, _ := res4["isError"].(bool); !isErr {
		t.Fatalf("expected isError=true for nested delegation over HTTP MCP, got %+v", out4)
	}

	// 4. Leaf using server-issued leafToken WITHOUT any delegation headers is STILL enforced at depth 1 (cannot escalate).
	leafToken, _ := sc["leafToken"].(string)
	if leafToken == "" {
		t.Fatalf("expected leafToken in governance_delegate_start response: %+v", sc)
	}
	payload5, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "tools/call",
		"params":  map[string]any{"name": "governance_delegate_start", "arguments": map[string]any{"purpose": "escalate"}},
	})
	r5 := e.apiCall(http.MethodPost, "/mcp", string(payload5), map[string]string{
		"Accept":        "application/json, text/event-stream",
		"Authorization": "Bearer " + leafToken,
	})
	var out5 map[string]any
	_ = json.Unmarshal([]byte(readBody(r5)), &out5)
	res5, _ := out5["result"].(map[string]any)
	if isErr, _ := res5["isError"].(bool); !isErr {
		t.Fatalf("expected leafToken without headers to fail nested delegation, got %+v", out5)
	}

	// 5. Leaf task override via X-Mawam-Task-Id header is rejected (401).
	r6 := e.apiCall(http.MethodPost, "/mcp", string(payload5), map[string]string{
		"Accept":          "application/json, text/event-stream",
		"Authorization":   "Bearer " + leafToken,
		"X-Mawam-Task-Id": "forged-other-task",
	})
	if r6.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 when leaf attempts X-Mawam-Task-Id override, got %d", r6.StatusCode)
	}

	// 6. Narrowed leaf (allowedProjects: ["p1"]) can access p1 with omitted delegation headers,
	//    cannot access p2 (same owner), and is immediately rejected (401) when parent MCP token is revoked.
	_ = e.apiCall(http.MethodPost, "/api/v1/projects", `{"id":"p1","name":"P1","kind":"frontend","stackId":"react"}`, nil)
	_ = e.apiCall(http.MethodPost, "/api/v1/projects", `{"id":"p2","name":"P2","kind":"frontend","stackId":"react"}`, nil)

	_, outNarrow := callMCPWithHeaders("governance_delegate_start", map[string]any{
		"purpose":         "p1 only leaf",
		"allowedProjects": []string{"p1"},
	}, nil)
	narrowSC, _ := outNarrow["result"].(map[string]any)["structuredContent"].(map[string]any)
	narrowLeaf, _ := narrowSC["leafToken"].(string)
	if narrowLeaf == "" {
		t.Fatalf("expected narrowed leafToken, got %+v", outNarrow)
	}

	callLeaf := func(tool string, args map[string]any) (*http.Response, map[string]any) {
		p, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      3,
			"method":  "tools/call",
			"params":  map[string]any{"name": tool, "arguments": args},
		})
		resp := e.apiCall(http.MethodPost, "/mcp", string(p), map[string]string{
			"Accept":        "application/json, text/event-stream",
			"Authorization": "Bearer " + narrowLeaf,
		})
		var decoded map[string]any
		_ = json.Unmarshal([]byte(readBody(resp)), &decoded)
		return resp, decoded
	}

	rp1, outP1 := callLeaf("project_development_status", map[string]any{"projectId": "p1"})
	rawP1, _ := json.Marshal(outP1)
	if rp1.StatusCode != http.StatusOK || strings.Contains(string(rawP1), "project_access_denied") {
		t.Fatalf("expected narrowed leaf to pass project authorization for p1, got %d %s", rp1.StatusCode, string(rawP1))
	}
	rp2, outP2 := callLeaf("project_development_status", map[string]any{"projectId": "p2"})
	rawP2, _ := json.Marshal(outP2)
	if rp2.StatusCode != http.StatusOK || !strings.Contains(string(rawP2), "project_access_denied") {
		t.Fatalf("expected narrowed leaf to be denied access to p2, got %d %s", rp2.StatusCode, string(rawP2))
	}

	// Revoke parent MCP token -> leaf immediately fails with 401.
	revResp := e.apiCall(http.MethodPost, "/api/v1/mcp/token/revoke", "{}", nil)
	if revResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 revoking parent MCP token, got %d", revResp.StatusCode)
	}
	rAfterRevoke, _ := callLeaf("project_development_status", map[string]any{"projectId": "p1"})
	if rAfterRevoke.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for leaf after parent MCP token revocation, got %d", rAfterRevoke.StatusCode)
	}
}
