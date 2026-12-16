package httpapi_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
)

func TestAIConversationStreamStopTraceAndLocalTrace(t *testing.T) {
	e, fx := newAIEnvWithLinks(t)
	e.signedIn()

	// Seed an initial linked account via connect + callback flow from ai_test or direct POST/GET?
	// Let's check: use the HTTP mux wrapper by adding extra endpoints? Instead test invalid IDs, not connected, and a connected user!
	convID := "11111111-1111-4111-8111-111111111111"

	// Not connected yet -> 409 Conflict
	if code, _ := e.getJSON("/api/v1/ai/conversations"); code != 409 {
		t.Fatalf("expected 409 when not connected, got %d", code)
	}
	if code, _ := e.getJSON("/api/v1/ai/conversations/" + convID); code != 409 {
		t.Fatalf("expected 409 for get conversation when not connected, got %d", code)
	}

	// Complete OIDC callback to connect Nexus link
	resp := e.do("GET", "/api/v1/ai/connect?return_to=//evil.com", nil, nil)
	if resp.StatusCode != 303 {
		t.Fatalf("connect status = %d", resp.StatusCode)
	}
	loc, _ := resp.Location()
	q := loc.Query()
	fx.mu.Lock()
	fx.nonce = q.Get("nonce")
	fx.mu.Unlock()
	cb := e.do("GET", "/api/v1/ai/callback?state="+q.Get("state")+"&code=good-code", nil, nil)
	if cb.StatusCode != 303 {
		t.Fatalf("callback status = %d", cb.StatusCode)
	}
	// Evil return_to falls back to /projects
	if retLoc := cb.Header.Get("Location"); retLoc != "/projects" {
		t.Fatalf("expected safe fallback /projects, got %q", retLoc)
	}

	// Invalid conversation ID and trace ID validation
	if resp := e.do("GET", "/api/v1/ai/conversations/bad-id", nil, nil); resp.StatusCode != 404 {
		t.Fatalf("expected 404 bad conv id, got %d", resp.StatusCode)
	}
	if resp := e.do("GET", "/api/v1/ai/conversations/bad-id/stream", nil, nil); resp.StatusCode != 404 {
		t.Fatalf("expected 404 bad conv stream id, got %d", resp.StatusCode)
	}
	if code, _ := e.post("/api/v1/ai/conversations/bad-id/stop", "{}", nil); code != 404 {
		t.Fatalf("expected 404 bad conv stop id, got %d", code)
	}
	if resp := e.do("GET", "/api/v1/ai/traces/bad!", nil, nil); resp.StatusCode != 404 {
		t.Fatalf("expected 404 bad trace id, got %d", resp.StatusCode)
	}
	if code, body := e.post("/api/v1/ai/conversations/"+convID+"/stop", "{}", nil); code != 404 || body["code"] == "not_found" {
		// fakeNexus doesn't implement /stop so it returns a raw 404 without Workspace problem JSON
		if code != 404 {
			t.Fatalf("expected relayed 404 from fakeNexus, got %d", code)
		}
	}
	if resp := e.do("GET", "/api/v1/ai/conversations/"+convID+"/stream", nil, nil); resp.StatusCode != 404 {
		t.Fatalf("expected relayed 404 on stream, got %d", resp.StatusCode)
	}
	if resp := e.do("GET", "/api/v1/ai/conversations/"+convID, nil, nil); resp.StatusCode != 404 {
		t.Fatalf("expected relayed 404 on get conversation, got %d", resp.StatusCode)
	}

	// Trace endpoint relay (fakeNexus doesn't mount /traces/ -> returns 404 relayed from upstream)
	traceResp := e.do("GET", "/api/v1/ai/traces/trace_12345678", nil, nil)
	if traceResp.StatusCode != 404 {
		t.Fatalf("expected upstream 404 relayed on trace, got %d", traceResp.StatusCode)
	}

	// Unconfigured assistant problem & relay from upstream error JSON
	eNoAI := newEnv(t, httpapi.Options{})
	eNoAI.signedIn()
	if code, _ := eNoAI.getJSON("/api/v1/ai/conversations"); code != 503 {
		t.Fatalf("expected 503 when AI unconfigured, got %d", code)
	}
	if resp := eNoAI.do("GET", "/api/v1/ai/connect", nil, nil); resp.StatusCode != 503 {
		t.Fatalf("expected 503 connect when AI unconfigured, got %d", resp.StatusCode)
	}

	// Build validation errors on aiMessage
	if code, _ := e.post("/api/v1/ai/messages", `{"content":""}`, nil); code != 422 {
		t.Fatalf("expected 422 empty message, got %d", code)
	}
	if code, _ := e.post("/api/v1/ai/messages", `{"content":"hi","action":"unknown_act"}`, nil); code != 422 {
		t.Fatalf("expected 422 unknown action, got %d", code)
	}
	if code, _ := e.post("/api/v1/ai/messages", `{"content":"hi","build":{"screen":-1}}`, nil); code != 422 {
		t.Fatalf("expected 422 bad build payload, got %d", code)
	}
	if code, _ := e.post("/api/v1/ai/messages", `{"content":"hi","mode":"invalid_mode"}`, nil); code != 422 {
		t.Fatalf("expected 422 invalid mode, got %d", code)
	}
	if code, _ := e.post("/api/v1/ai/messages", `{"content":"hi","project_id":"bad!"}`, nil); code != 422 {
		t.Fatalf("expected 422 invalid project_id, got %d", code)
	}
	if code, _ := e.post("/api/v1/ai/messages", `{"content":"hi","project_id":"missing-proj"}`, nil); code != 404 {
		t.Fatalf("expected 404 missing project_id, got %d", code)
	}
	if code, _ := e.post("/api/v1/ai/messages", `{"content":"hi","reference_project_ids":["bad!"]}`, nil); code != 422 {
		t.Fatalf("expected 422 bad ref project id, got %d", code)
	}
	if code, _ := e.post("/api/v1/ai/messages", `{"content":"hi","reference_project_ids":["missing-ref"]}`, nil); code != 404 {
		t.Fatalf("expected 404 missing ref project id, got %d", code)
	}
}

func TestResumableAssetUploadEdgeCasesAndErrors(t *testing.T) {
	dir := t.TempDir()
	e := newEnv(t, httpapi.Options{ProjectsDir: dir})
	e.signedIn()

	if code, _ := e.post("/api/v1/projects", sampleProjectJSON("p-up", "UploadApp", "frontend", "react", "vite", ""), nil); code != 201 {
		t.Fatalf("create project: %d", code)
	}

	// Bad upload create requests
	if code, _ := e.post("/api/v1/projects/p-up/assets/uploads", `{bad`, nil); code != 400 {
		t.Fatalf("bad json create: %d", code)
	}
	if code, _ := e.post("/api/v1/projects/p-up/assets/uploads", `{"fileName":"x.exe","mimeType":"application/x-msdownload","size":10}`, nil); code != 415 {
		t.Fatalf("unsupported mime create: %d", code)
	}
	if code, _ := e.post("/api/v1/projects/p-up/assets/uploads", `{"fileName":"big.png","mimeType":"image/png","size":104857600}`, nil); code != 413 {
		t.Fatalf("too large create: %d", code)
	}
	if code, _ := e.post("/api/v1/projects/missing/assets/uploads", `{"fileName":"a.png","mimeType":"image/png","size":10}`, nil); code != 404 {
		t.Fatalf("missing project create: %d", code)
	}
	if code, _ := e.post("/api/v1/projects/bad!id/assets/uploads", `{"fileName":"a.png","mimeType":"image/png","size":10}`, nil); code != 400 {
		t.Fatalf("bad project id create: %d", code)
	}

	// Create valid session
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 32)...)
	code, created := e.post("/api/v1/projects/p-up/assets/uploads", `{"fileName":"hero.png","mimeType":"image/png","size":40}`, nil)
	if code != 201 {
		t.Fatalf("create upload: %d %v", code, created)
	}
	upID, _ := created["id"].(string)

	// HEAD missing / bad ID
	if resp := e.do("HEAD", "/api/v1/projects/p-up/assets/uploads/not-uuid", nil, nil); resp.StatusCode != 404 {
		t.Fatalf("HEAD bad uuid: %d", resp.StatusCode)
	}
	if resp := e.do("HEAD", "/api/v1/projects/p-up/assets/uploads/"+upID, nil, nil); resp.StatusCode != 204 {
		t.Fatalf("HEAD valid: %d", resp.StatusCode)
	}

	// PATCH wrong content-type / bad offset / offset mismatch / empty piece / oversize piece / wrong magic bytes
	patchReq := func(id, ct, off string, body []byte) *http.Response {
		req, _ := http.NewRequest("PATCH", "http://localhost/api/v1/projects/p-up/assets/uploads/"+id, strings.NewReader(string(body)))
		req.Header.Set("Origin", "http://localhost")
		if ct != "" {
			req.Header.Set("Content-Type", ct)
		}
		if off != "" {
			req.Header.Set("Upload-Offset", off)
		}
		for k, v := range e.jar {
			req.AddCookie(&http.Cookie{Name: k, Value: v})
		}
		r, err := e.app.Test(req, 5000)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := patchReq(upID, "application/json", "0", png[:10]); r.StatusCode != 415 {
		t.Fatalf("PATCH wrong ct: %d", r.StatusCode)
	}
	if r := patchReq(upID, "application/offset+octet-stream", "-1", png[:10]); r.StatusCode != 400 {
		t.Fatalf("PATCH bad offset: %d", r.StatusCode)
	}
	if r := patchReq(upID, "application/offset+octet-stream", "5", png[:10]); r.StatusCode != 409 {
		t.Fatalf("PATCH mismatch offset: %d", r.StatusCode)
	}
	if r := patchReq(upID, "application/offset+octet-stream", "0", nil); r.StatusCode != 400 {
		t.Fatalf("PATCH empty piece: %d", r.StatusCode)
	}
	if r := patchReq(upID, "application/offset+octet-stream", "0", make([]byte, 50)); r.StatusCode != 400 {
		t.Fatalf("PATCH exceeding declared size: %d", r.StatusCode)
	}

	// Complete in two valid pieces
	if r := patchReq(upID, "application/offset+octet-stream", "0", png[:20]); r.StatusCode != 204 {
		t.Fatalf("PATCH piece 1: %d", r.StatusCode)
	}
	r2 := patchReq(upID, "application/offset+octet-stream", "20", png[20:])
	if r2.StatusCode != 201 {
		b, _ := io.ReadAll(r2.Body)
		t.Fatalf("PATCH final piece: %d %s", r2.StatusCode, b)
	}
	var fin map[string]any
	_ = json.NewDecoder(r2.Body).Decode(&fin)
	if fin["storageKey"] == "" {
		t.Fatalf("expected storageKey in completed upload, got %v", fin)
	}

	// Delete an upload session
	_, c2 := e.post("/api/v1/projects/p-up/assets/uploads", `{"fileName":"hero2.png","mimeType":"image/png","size":40}`, nil)
	delID, _ := c2["id"].(string)
	if resp := e.do("DELETE", "/api/v1/projects/p-up/assets/uploads/"+delID, nil, nil); resp.StatusCode != 204 {
		t.Fatalf("DELETE upload: %d", resp.StatusCode)
	}

	_ = httptest.NewRequest("GET", "/", nil)
}

func TestAIMessageReferencesSpecAndQueryCodegenErrors(t *testing.T) {
	e, fx := newAIEnvWithLinks(t)
	e.signedIn()

	// Connect assistant
	resp := e.do("GET", "/api/v1/ai/connect", nil, nil)
	loc, _ := resp.Location()
	fx.mu.Lock()
	fx.nonce = loc.Query().Get("nonce")
	fx.mu.Unlock()
	_ = e.do("GET", "/api/v1/ai/callback?state="+loc.Query().Get("state")+"&code=good-code", nil, nil)

	// Create target backend project + reference database project
	if code, _ := e.post("/api/v1/projects", sampleProjectJSON("p-be", "OrderAPI", "backend", "nodejs", "express", ""), nil); code != 201 {
		t.Fatalf("create backend proj: %d", code)
	}
	if code, _ := e.post("/api/v1/projects", sampleProjectJSON("p-db", "OrderDB", "database", "postgres", "", ""), nil); code != 201 {
		t.Fatalf("create db proj: %d", code)
	}

	// Invalid mode check already covered earlier; send valid aiMessage with reference project, attachments, action, continuation_checkpoint -> 200 SSE stream
	msgBody := `{
		"content":"build it",
		"mode":"planner",
		"project_id":"p-be",
		"reference_project_ids":["p-be","p-db"],
		"action":"approve_handoff",
		"validation_issues":["issue1"],
		"continuation_checkpoint":{"plan_id":"plan-1","completed_route_ids":["r1"]},
		"attachments":[{"name":"spec.txt","mimeType":"text/plain","data":"aGk="}]
	}`
	sseResp := e.doJSONRaw("POST", "/api/v1/ai/messages", msgBody)
	if sseResp.StatusCode != 200 {
		b, _ := io.ReadAll(sseResp.Body)
		t.Fatalf("expected 200 SSE on aiMessage, got %d: %s", sseResp.StatusCode, b)
	}
	sseBytes, _ := io.ReadAll(sseResp.Body)
	if !strings.Contains(string(sseBytes), `"type":"done"`) {
		t.Fatalf("expected done event in SSE stream, got %q", string(sseBytes))
	}

	// Spec endpoints: PUT too large, PUT ok, POST approve
	if code, _ := e.put("/api/v1/ai/conversations/11111111-1111-4111-8111-111111111111/spec", strings.Repeat("a", 210*1024)); code != 413 {
		t.Fatalf("expected 413 for huge spec, got %d", code)
	}
	if code, _ := e.put("/api/v1/ai/conversations/11111111-1111-4111-8111-111111111111/spec", `{"title":"Spec"}`); code != 422 {
		t.Fatalf("expected 422 relay on PUT spec, got %d", code)
	}
	if code, _ := e.post("/api/v1/ai/conversations/11111111-1111-4111-8111-111111111111/spec/approve", `{}`, nil); code < 200 || code >= 500 {
		t.Fatalf("expected 2xx/4xx relay on approve spec, got %d", code)
	}

	// Query handler validation & destructive SQL edge cases
	if code, _ := e.post("/api/v1/projects/p-db/query", `{"sql":""}`, nil); code != 400 {
		t.Fatalf("empty sql: %d", code)
	}
	if code, _ := e.post("/api/v1/projects/p-db/query", `{"sql":"SELECT 1","schema":"bad\u0001"}`, nil); code != 400 {
		t.Fatalf("invalid schema: %d", code)
	}
	tooManyParams := make([]string, 260)
	pb, _ := json.Marshal(map[string]any{"sql": "SELECT 1", "params": tooManyParams})
	if code, _ := e.post("/api/v1/projects/p-db/query", string(pb), nil); code != 400 {
		t.Fatalf("too many params: %d", code)
	}
	hugeParam := strings.Repeat("x", 40*1024)
	pb2, _ := json.Marshal(map[string]any{"sql": "SELECT 1", "params": []string{hugeParam}})
	if code, _ := e.post("/api/v1/projects/p-db/query", string(pb2), nil); code != 400 {
		t.Fatalf("huge param: %d", code)
	}
	// Destructive statements with comments/quoted strings stripped
	destSQL := "-- DROP TABLE fake\n/* UPDATE t SET a=1 */ SELECT 'DELETE FROM x', \"ALTER\", [TRUNCATE]; TRUNCATE TABLE Users; DELETE FROM Users; UPDATE Users SET Active=0; ALTER TABLE Users ADD x int; DROP TABLE Users"
	dbDestBody, _ := json.Marshal(map[string]any{"sql": destSQL, "readOnly": false})
	if code, body := e.post("/api/v1/projects/p-db/query", string(dbDestBody), nil); code != 400 || body["code"] != "confirmation_required" {
		t.Fatalf("expected confirmation_required, got %d %v", code, body)
	}
	// Query history list & clear on existing project
	if code, _ := e.getJSON("/api/v1/projects/p-db/query/history"); code != 200 {
		t.Fatalf("list query history: %d", code)
	}
	if resp := e.apiCall("DELETE", "/api/v1/projects/p-db/query/history", "", map[string]string{"Origin": issuer, "Content-Type": "application/json"}); resp.StatusCode != 204 {
		t.Fatalf("clear query history: %d", resp.StatusCode)
	}

	// Codegen error branches (unsupported stack, redis_required, missing artifacts, unconfigured sandbox)
	if code, body := e.post("/api/v1/projects/p-db/codegen", `{}`, nil); code != 400 || body["code"] != "unsupported_stack" {
		t.Fatalf("expected unsupported_stack for database project, got %d %v", code, body)
	}
	wfProj := `{"id":"p-wf","name":"WfAPI","kind":"backend","stackId":"nodejs","frameworkId":"express","redisEnabled":false,"elements":[{"id":"w1","type":"flow","kind":"workflow","name":"OrderFlow"}]}`
	if code, _ := e.post("/api/v1/projects", wfProj, nil); code != 201 {
		t.Fatalf("create wf project: %d", code)
	}
	if code, body := e.post("/api/v1/projects/p-wf/codegen", `{}`, nil); code != 400 || body["code"] != "redis_required" {
		t.Fatalf("expected redis_required, got %d %v", code, body)
	}
	if code, _ := e.getJSON("/api/v1/projects/p-be/codegen/latest"); code != 404 {
		t.Fatalf("expected 404 latest codegen before publish, got %d", code)
	}
	if resp := e.do("GET", "/api/v1/projects/p-be/codegen/download", nil, nil); resp.StatusCode != 404 {
		t.Fatalf("expected 404 download codegen before publish, got %d", resp.StatusCode)
	}
	if code, body := e.post("/api/v1/projects/p-be/tests/run", `{}`, nil); code != 409 || body["code"] != "code_not_generated" {
		t.Fatalf("expected 409 code_not_generated, got %d %v", code, body)
	}
	if code, _ := e.getJSON("/api/v1/toolchains"); code != 503 {
		t.Fatalf("expected 503 toolchains when sandbox unconfigured, got %d", code)
	}
	if code, _ := e.post("/api/v1/toolchains/nodejs/install", `{}`, nil); code != 503 {
		t.Fatalf("expected 503 installToolchain when sandbox unconfigured, got %d", code)
	}

	// Project delete cleanup & invalid project IDs
	if resp := e.doJSONRaw("DELETE", "/api/v1/projects/bad!id", ""); resp.StatusCode != 400 {
		t.Fatalf("expected 400 bad project id delete, got %d", resp.StatusCode)
	}
	if resp := e.doJSONRaw("DELETE", "/api/v1/projects/p-wf", ""); resp.StatusCode != 204 {
		t.Fatalf("delete p-wf failed: %d", resp.StatusCode)
	}
	if code, _ := e.getJSON("/api/v1/projects/p-wf"); code != 404 {
		t.Fatalf("expected 404 after delete, got %d", code)
	}
	if resp := e.do("GET", "/api/v1/projects/bad!id", nil, nil); resp.StatusCode != 400 {
		t.Fatalf("expected 400 get invalid project id, got %d", resp.StatusCode)
	}
	if code, _ := e.put("/api/v1/projects/p-be", `{"id":"other","name":"X","kind":"backend","stackId":"nodejs"}`); code != 400 {
		t.Fatalf("expected 400 mismatched project id PUT, got %d", code)
	}
}

func (e *env) getJSON(path string) (int, map[string]any) {
	resp := e.do("GET", path, nil, nil)
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func (e *env) doJSONRaw(method, path, body string) *http.Response {
	e.t.Helper()
	req := httptest.NewRequest(method, "http://localhost"+path, strings.NewReader(body))
	req.Header.Set("Origin", "http://localhost")
	req.Header.Set("Content-Type", "application/json")
	for k, v := range e.jar {
		req.AddCookie(&http.Cookie{Name: k, Value: v})
	}
	resp, err := e.app.Test(req, -1)
	if err != nil {
		e.t.Fatal(err)
	}
	return resp
}

func (e *env) put(path, body string) (int, map[string]any) {
	resp := e.doJSONRaw("PUT", path, body)
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}
