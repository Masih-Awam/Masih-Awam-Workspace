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
	if r := e.apiCall("GET", "/api/v1/projects/p1/assistant-candidate", "", map[string]string{"Origin": issuer}); r.StatusCode != 401 {
		t.Errorf("GET without session: %d, want 401", r.StatusCode)
	}
	if r := e.apiCall("PUT", "/api/v1/projects/p1/assistant-candidate", `{}`, map[string]string{"Origin": issuer}); r.StatusCode != 401 {
		t.Errorf("PUT without session: %d, want 401", r.StatusCode)
	}
	e.signedIn()
	if r := e.apiCall("PUT", "/api/v1/projects/p1/assistant-candidate", `{}`, map[string]string{"Origin": "https://evil.example"}); r.StatusCode != 403 {
		t.Errorf("PUT foreign Origin: %d, want 403", r.StatusCode)
	}
	if r := e.apiCall("DELETE", "/api/v1/projects/p1/assistant-candidate/x", "", map[string]string{"Origin": "https://evil.example", "Content-Type": "application/json"}); r.StatusCode != 403 {
		t.Errorf("DELETE foreign Origin: %d, want 403", r.StatusCode)
	}
}

func TestCandidateIsRevisionBoundDurableAndExplicitlyDiscarded(t *testing.T) {
	e := newEnv(t, httpapi.Options{})
	e.signedIn()
	if st, body := candidateReq(e, "POST", "/api/v1/projects", strings.Replace(candidateProject, "%s", "", 1)); st != 201 {
		t.Fatalf("create project: %d %v", st, body)
	}
	path := "/api/v1/projects/fe-cand/assistant-candidate"

	if st, _ := candidateReq(e, "GET", path, ""); st != 404 {
		t.Fatalf("no candidate yet: %d, want 404", st)
	}

	_, revBody := candidateReq(e, "GET", "/api/v1/projects/fe-cand/revision", "")
	put := `{"expected_base_revision":"` + revBody["revision"].(string) + `","operation_id":"op-1","status":"rejected","trace_id":"4bf92f3577b34da6a3ce929d0e0e4736","payload":"{\"actions\":[{\"name\":\"SaveSku\"}]}","diagnostics":["action SaveSku step 1: assign target \"Skus\" is not a variable"]}`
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
	if st, body := candidateReq(e, "PUT", "/api/v1/projects/fe-cand", strings.Replace(changed, `"updatedAt":1000`, `"updatedAt":2000`, 1)); st != 200 && st != 204 {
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
	if st, body := candidateReq(e, "POST", "/api/v1/projects", strings.Replace(candidateProject, "%s", "", 1)); st != 201 {
		t.Fatalf("create project: %d %v", st, body)
	}
	path := "/api/v1/projects/fe-cand/assistant-candidate"
	for name, body := range map[string]string{
		"bad status":       `{"status":"applied","payload":"{}"}`,
		"empty payload":    `{"status":"rejected","payload":""}`,
		"non-json payload": `{"status":"rejected","payload":"not json"}`,
	} {
		if st, out := candidateReq(e, "PUT", path, body); st != 422 {
			t.Errorf("%s: %d %v, want 422", name, st, out)
		}
	}
	if st, _ := candidateReq(e, "PUT", "/api/v1/projects/missing-proj/assistant-candidate", `{"status":"rejected","payload":"{}"}`); st != 404 {
		t.Errorf("unknown project: %d, want 404", st)
	}
}

func TestCandidateConcurrencyIdentityAndExactDelete(t *testing.T) {
	e := newEnv(t, httpapi.Options{})
	e.signedIn()
	if st, body := candidateReq(e, "POST", "/api/v1/projects", strings.Replace(candidateProject, "%s", "", 1)); st != 201 {
		t.Fatalf("create project: %d %v", st, body)
	}
	path := "/api/v1/projects/fe-cand/assistant-candidate"

	st, rev := candidateReq(e, "GET", "/api/v1/projects/fe-cand/revision", "")
	if st != 200 || rev["revision"] == "" {
		t.Fatalf("revision: %d %v", st, rev)
	}
	// A stale expectation is refused (server-side CAS), never silently bound to the current revision.
	st, stale := candidateReq(e, "PUT", path, `{"status":"rejected","expected_base_revision":"rev-0000000000000000","payload":"{\"a\":1}","diagnostics":[]}`)
	if st != 409 || stale["code"] != "stale_revision" {
		t.Fatalf("stale expectation: %d %v", st, stale)
	}

	if st, out := candidateReq(e, "PUT", path, `{"status":"rejected","payload":"{\"a\":1}","diagnostics":[]}`); st != 422 || out["code"] != "invalid_revision" {
		t.Fatalf("a candidate without an expected revision: %d %v, want 422 invalid_revision", st, out)
	}

	first := `{"status":"rejected","expected_base_revision":"` + rev["revision"].(string) + `","operation_id":"op-1","conversation_id":"c-1","approval_revision":2,"contract_digest":"cd-1","catalog_version":"2.0","task_id":"R1","payload":"{\"first\":1}","diagnostics":["d1"]}`
	st, a := candidateReq(e, "PUT", path, first)
	if st != 200 || a["id"] == "" {
		t.Fatalf("first put: %d %v", st, a)
	}
	st, b := candidateReq(e, "PUT", path, strings.Replace(strings.Replace(first, `{\"first\":1}`, `{\"second\":2}`, 1), "op-1", "op-2", 1))
	if st != 200 || b["id"] == a["id"] {
		t.Fatalf("second put: %d %v", st, b)
	}

	// The same payload may not be rebound to other work: its lineage is immutable, the original stays intact.
	rebound := strings.Replace(first, "op-1", "op-9", 1)
	if st, out := candidateReq(e, "PUT", path, rebound); st != 409 || out["code"] != "candidate_identity_conflict" {
		t.Fatalf("rebinding the same payload: %d %v, want 409 candidate_identity_conflict", st, out)
	}
	if st, again := candidateReq(e, "PUT", path, first); st != 200 || again["id"] != a["id"] {
		t.Fatalf("an identical repeat is idempotent: %d %v", st, again)
	}

	// The identity is stored and returned, and an exact candidate can be read by id.
	st, got := candidateReq(e, "GET", path+"?id="+a["id"].(string), "")
	if st != 200 || got["id"] != a["id"] || got["operation_id"] != "op-1" || got["contract_digest"] != "cd-1" || got["approval_revision"].(float64) != 2 || got["task_id"] != "R1" {
		t.Fatalf("get by id: %d %v", st, got)
	}

	// Deleting with the wrong digest never deletes: an older operation cannot remove a newer candidate.
	r := e.apiCall("DELETE", path+"/"+b["id"].(string), "", map[string]string{"Origin": issuer, "Content-Type": "application/json", "If-Match": a["digest"].(string)})
	if r.StatusCode != 409 {
		t.Fatalf("delete with another candidate's digest: %d, want 409", r.StatusCode)
	}
	if st, still := candidateReq(e, "GET", path+"?id="+b["id"].(string), ""); st != 200 || still["id"] != b["id"] {
		t.Fatalf("newer candidate must survive: %d %v", st, still)
	}
	// Deleting the exact candidate leaves the other one.
	r = e.apiCall("DELETE", path+"/"+a["id"].(string), "", map[string]string{"Origin": issuer, "Content-Type": "application/json", "If-Match": a["digest"].(string)})
	if r.StatusCode != 204 {
		t.Fatalf("exact delete: %d, want 204", r.StatusCode)
	}
	if st, _ := candidateReq(e, "GET", path+"?id="+a["id"].(string), ""); st != 404 {
		t.Fatalf("deleted candidate: %d, want 404", st)
	}
	if st, other := candidateReq(e, "GET", path+"?id="+b["id"].(string), ""); st != 200 || other["operation_id"] != "op-2" {
		t.Fatalf("the other candidate must remain: %d %v", st, other)
	}
}

func TestCandidateStagedBeforeASaveIsRefusedAfterIt(t *testing.T) {
	e := newEnv(t, httpapi.Options{})
	e.signedIn()
	if st, body := candidateReq(e, "POST", "/api/v1/projects", strings.Replace(candidateProject, "%s", "", 1)); st != 201 {
		t.Fatalf("create project: %d %v", st, body)
	}
	path := "/api/v1/projects/fe-cand/assistant-candidate"
	_, rev := candidateReq(e, "GET", "/api/v1/projects/fe-cand/revision", "")
	// The project is saved after the candidate was generated against `rev`.
	changed := strings.Replace(candidateProject, "%s", `{"id":"sc-1","kind":"screen","name":"Home","route":"/","widgets":[]}`, 1)
	if st, body := candidateReq(e, "PUT", "/api/v1/projects/fe-cand", strings.Replace(changed, `"updatedAt":1000`, `"updatedAt":2000`, 1)); st != 200 && st != 204 {
		t.Fatalf("save project: %d %v", st, body)
	}
	st, out := candidateReq(e, "PUT", path, `{"status":"rejected","expected_base_revision":"`+rev["revision"].(string)+`","payload":"{\"a\":1}","diagnostics":["d"]}`)
	if st != 409 || out["code"] != "stale_revision" {
		t.Fatalf("a candidate generated before a save must be refused after it: %d %v", st, out)
	}
	if st, _ := candidateReq(e, "GET", path, ""); st != 404 {
		t.Fatalf("nothing may have been retained: %d", st)
	}
}
