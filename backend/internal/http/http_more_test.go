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

func TestQueryAndCodegenErrors(t *testing.T) {
	e := newEnv(t, httpapi.Options{})
	e.signedIn()

	// Create target backend project + database project
	if code, _ := e.post("/api/v1/projects", sampleProjectJSON("p-be", "OrderAPI", "backend", "nodejs", "express", ""), nil); code != 201 {
		t.Fatalf("create backend proj: %d", code)
	}
	if code, _ := e.post("/api/v1/projects", sampleProjectJSON("p-db", "OrderDB", "database", "postgres", "", ""), nil); code != 201 {
		t.Fatalf("create db proj: %d", code)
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
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Host = "localhost"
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
