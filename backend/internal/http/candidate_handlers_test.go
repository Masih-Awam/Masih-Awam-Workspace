package httpapi_test

import (
	"encoding/json"
	"strings"
	"testing"

	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
)

const candidateProject = `{"id":"fe-cand","name":"Stock Opname","description":"","kind":"frontend","stackId":"react","colorId":"green","updatedAt":1000,"elements":[%s]}`

func candidateReq(e *env, method, path, body string) (int, map[string]any) {
	e.t.Helper()
	hdr := map[string]string{"Origin": issuer}
	if method == "DELETE" {
		hdr["Content-Type"] = "application/json"
	}
	r := e.apiCall(method, path, body, hdr)
	raw := readBody(r)
	var out map[string]any
	_ = json.Unmarshal([]byte(raw), &out)
	return r.StatusCode, out
}

func TestCandidateRoutesRequireSessionAndSameOrigin(t *testing.T) {
	e := newEnv(t, httpapi.Options{})
	if r := e.apiCall("GET", "/api/projects/p1/assistant-candidate", "", map[string]string{"Origin": issuer}); r.StatusCode != 401 {
		t.Errorf("GET without session: %d, want 401", r.StatusCode)
	}
	if r := e.apiCall("PUT", "/api/projects/p1/assistant-candidate", `{}`, map[string]string{"Origin": issuer}); r.StatusCode != 401 {
		t.Errorf("PUT without session: %d, want 401", r.StatusCode)
	}
	e.signedIn()
	if r := e.apiCall("PUT", "/api/projects/p1/assistant-candidate", `{}`, map[string]string{"Origin": "https://evil.example"}); r.StatusCode != 403 {
		t.Errorf("PUT foreign Origin: %d, want 403", r.StatusCode)
	}
	if r := e.apiCall("DELETE", "/api/projects/p1/assistant-candidate/x", "", map[string]string{"Origin": "https://evil.example", "Content-Type": "application/json"}); r.StatusCode != 403 {
		t.Errorf("DELETE foreign Origin: %d, want 403", r.StatusCode)
	}
}

func TestCandidateIsRevisionBoundDurableAndExplicitlyDiscarded(t *testing.T) {
	e := newEnv(t, httpapi.Options{})
	e.signedIn()
	if st, body := candidateReq(e, "POST", "/api/projects", strings.Replace(candidateProject, "%s", "", 1)); st != 201 {
		t.Fatalf("create project: %d %v", st, body)
	}
	path := "/api/projects/fe-cand/assistant-candidate"

	if st, _ := candidateReq(e, "GET", path, ""); st != 404 {
		t.Fatalf("no candidate yet: %d, want 404", st)
	}

	put := `{"operation_id":"op-1","status":"rejected","trace_id":"4bf92f3577b34da6a3ce929d0e0e4736","payload":"{\"actions\":[{\"name\":\"SaveSku\"}]}","diagnostics":["action SaveSku step 1: assign target \"Skus\" is not a variable"]}`
	st, saved := candidateReq(e, "PUT", path, put)
	if st != 200 || saved["base_revision"] == "" || saved["digest"] == "" {
		t.Fatalf("put: %d %v", st, saved)
	}
	// Saving the identical payload again is idempotent.
	if st, again := candidateReq(e, "PUT", path, put); st != 200 || again["digest"] != saved["digest"] {
		t.Fatalf("idempotent put: %d %v", st, again)
	}

	st, got := candidateReq(e, "GET", path, "")
	if st != 200 || got["stale"] != false || got["status"] != "rejected" || got["base_revision"] != saved["base_revision"] {
		t.Fatalf("get: %d %v", st, got)
	}
	// The exact payload and the first-cause diagnostic are preserved verbatim.
	if got["payload"] != `{"actions":[{"name":"SaveSku"}]}` {
		t.Fatalf("payload not preserved: %v", got["payload"])
	}
	if d, _ := got["diagnostics"].([]any); len(d) != 1 || !strings.Contains(d[0].(string), `assign target "Skus"`) {
		t.Fatalf("diagnostics not preserved: %v", got["diagnostics"])
	}

	// The saved project moves on: the candidate is reported stale so the client stops instead of replaying it.
	changed := strings.Replace(candidateProject, "%s", `{"id":"sc-1","kind":"screen","name":"Home","route":"/","widgets":[]}`, 1)
	if st, body := candidateReq(e, "PUT", "/api/projects/fe-cand", strings.Replace(changed, `"updatedAt":1000`, `"updatedAt":2000`, 1)); st != 200 && st != 204 {
		t.Fatalf("save project: %d %v", st, body)
	}
	st, got = candidateReq(e, "GET", path, "")
	if st != 200 || got["stale"] != true || got["current_revision"] == got["base_revision"] {
		t.Fatalf("expected stale candidate, got %d %v", st, got)
	}

	// Only an explicit authorized discard removes it.
	if st, _ := candidateReq(e, "DELETE", path+"/"+got["id"].(string), ""); st != 204 {
		t.Fatalf("discard: %d, want 204", st)
	}
	if st, _ := candidateReq(e, "GET", path, ""); st != 404 {
		t.Fatalf("after discard: %d, want 404", st)
	}
}

func TestCandidateRejectsInvalidInput(t *testing.T) {
	e := newEnv(t, httpapi.Options{})
	e.signedIn()
	if st, body := candidateReq(e, "POST", "/api/projects", strings.Replace(candidateProject, "%s", "", 1)); st != 201 {
		t.Fatalf("create project: %d %v", st, body)
	}
	path := "/api/projects/fe-cand/assistant-candidate"
	for name, body := range map[string]string{
		"bad status":       `{"status":"applied","payload":"{}"}`,
		"empty payload":    `{"status":"rejected","payload":""}`,
		"non-json payload": `{"status":"rejected","payload":"not json"}`,
	} {
		if st, out := candidateReq(e, "PUT", path, body); st != 422 {
			t.Errorf("%s: %d %v, want 422", name, st, out)
		}
	}
	if st, _ := candidateReq(e, "PUT", "/api/projects/missing-proj/assistant-candidate", `{"status":"rejected","payload":"{}"}`); st != 404 {
		t.Errorf("unknown project: %d, want 404", st)
	}
}
