package httpapi_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

func TestQueryRoutesRequireSessionAndCSRF(t *testing.T) {
	e, _ := newSandboxEnv(t)
	if r := e.apiCall("GET", "/api/v1/projects/p1/query/history", "", map[string]string{"Origin": issuer}); r.StatusCode != 401 {
		t.Errorf("GET history without session: %d, want 401", r.StatusCode)
	}
	if r := e.apiCall("POST", "/api/v1/projects/p1/query", `{"sql":"SELECT 1"}`, map[string]string{"Origin": issuer}); r.StatusCode != 401 {
		t.Errorf("POST query without session: %d, want 401", r.StatusCode)
	}
	if r := e.apiCall("DELETE", "/api/v1/projects/p1/query/history", "", map[string]string{"Origin": issuer, "Content-Type": "application/json"}); r.StatusCode != 401 {
		t.Errorf("DELETE history without session: %d, want 401", r.StatusCode)
	}

	e.signedIn()
	if r := e.apiCall("POST", "/api/v1/projects/p1/query", `{"sql":"SELECT 1"}`, map[string]string{"Origin": "https://evil.example"}); r.StatusCode != 403 {
		t.Errorf("POST query foreign Origin: %d, want 403", r.StatusCode)
	}
	if r := e.apiCall("DELETE", "/api/v1/projects/p1/query/history", "", map[string]string{"Origin": "https://evil.example", "Content-Type": "application/json"}); r.StatusCode != 403 {
		t.Errorf("DELETE history foreign Origin: %d, want 403", r.StatusCode)
	}
}

func TestExecuteQueryGuardrailsAndHistoryLifecycle(t *testing.T) {
	e, fake := newSandboxEnv(t)
	e.signedIn()

	projBody := `{"id":"pg-q","name":"PG Query","description":"","kind":"database","stackId":"postgres","colorId":"green","schemas":["public"],"database":{"engine":"postgres","host":"shared-postgres","port":5432,"database":"shared","username":"postgres","ssl":{"mode":"disable","files":{},"trustServerCertificate":false,"hostNameInCertificate":"","serverDn":""}},"updatedAt":1000,"elements":[]}`
	if r := e.apiCall("POST", "/api/v1/projects", projBody, map[string]string{"Origin": issuer}); r.StatusCode != 201 {
		t.Fatalf("create project: %d %s", r.StatusCode, readBody(r))
	}

	// 1. Destructive SQL in read-write mode requires confirmation.
	status, res := e.post("/api/v1/projects/pg-q/query", `{"sql":"DROP TABLE \"Company\"","readOnly":false,"confirmDestructive":false}`, nil)
	if status != 400 || res["error"] != "confirmation_required" {
		t.Fatalf("expected confirmation_required, got %d %v", status, res)
	}

	// 2. Comments / strings containing DROP should NOT trigger confirmation.
	v := "1"
	fake.dataRes = projectdb.DataResult{
		OK:         true,
		Message:    "Returned 1 row.",
		Columns:    []projectdb.ColumnInfo{{Name: "val", Type: "int4", Nullable: true, ReadOnly: true}},
		Rows:       [][]*string{{&v}},
		DurationMs: 4,
		CommandTag: "SELECT 1",
	}
	status, res = e.post("/api/v1/projects/pg-q/query", `{"sql":"-- DROP TABLE\nSELECT 'DROP TABLE' AS val","readOnly":false,"confirmDestructive":false}`, nil)
	if status != 200 || res["ok"] != true {
		t.Fatalf("expected comment/string query to succeed, got %d %v", status, res)
	}

	// 3. History was recorded and can be listed & cleared.
	listResp := e.apiCall("GET", "/api/v1/projects/pg-q/query/history", "", nil)
	var history []map[string]any
	if err := json.Unmarshal([]byte(readBody(listResp)), &history); err != nil || len(history) != 1 {
		t.Fatalf("list history: %d %v %s", listResp.StatusCode, err, readBody(listResp))
	}

	delResp := e.apiCall("DELETE", "/api/v1/projects/pg-q/query/history", "", map[string]string{"Origin": issuer, "Content-Type": "application/json"})
	if delResp.StatusCode != 204 {
		t.Fatalf("clear history: %d", delResp.StatusCode)
	}
	listResp2 := e.apiCall("GET", "/api/v1/projects/pg-q/query/history", "", nil)
	var history2 []map[string]any
	if err := json.Unmarshal([]byte(readBody(listResp2)), &history2); err != nil || len(history2) != 0 {
		t.Fatalf("expected empty history after clear, got %d %v", listResp2.StatusCode, history2)
	}

	// 4. Parameter count limit (> 256)
	manyParams := make([]string, 257)
	manyBody, _ := json.Marshal(map[string]any{"sql": "SELECT 1", "params": manyParams})
	status, res = e.post("/api/v1/projects/pg-q/query", string(manyBody), nil)
	if status != 400 || res["error"] != "too_many_params" {
		t.Fatalf("expected 400 too_many_params for >256 params, got %d %v", status, res)
	}

	// 5. Parameter total byte limit (> 32KB)
	largeBody, _ := json.Marshal(map[string]any{"sql": "SELECT $1", "params": []string{strings.Repeat("x", 33*1024)}})
	status, res = e.post("/api/v1/projects/pg-q/query", string(largeBody), nil)
	if status != 400 || res["error"] != "params_too_large" {
		t.Fatalf("expected 400 params_too_large for >32KB params, got %d %v", status, res)
	}

	// 6. recordHistory=false executes query without persisting to SQL Console history
	status, res = e.post("/api/v1/projects/pg-q/query", `{"sql":"SELECT 1 AS val","readOnly":true,"recordHistory":false}`, nil)
	if status != 200 || res["ok"] != true || res["history"] != nil {
		t.Fatalf("expected 200 without history, got %d %v", status, res)
	}
	listResp3 := e.apiCall("GET", "/api/v1/projects/pg-q/query/history", "", nil)
	var history3 []map[string]any
	if err := json.Unmarshal([]byte(readBody(listResp3)), &history3); err != nil || len(history3) != 0 {
		t.Fatalf("expected history to remain empty when recordHistory=false, got %d %v", listResp3.StatusCode, history3)
	}

	// 7. Destructive dialect/tautology/multi-statement checks require confirmation
	for _, unsafeSQL := range []string{
		"DELETE FROM users WHERE 1=1",
		"UPDATE users SET role='admin' WHERE true",
		"GRANT ALL PRIVILEGES ON TABLE users TO public",
		"ATTACH DATABASE '/tmp/x.db' AS x",
		"PRAGMA writable_schema = ON",
		"SELECT 1; DELETE FROM users WHERE id = 1",
		"DO $$ BEGIN DROP TABLE users; END $$",
	} {
		body, _ := json.Marshal(map[string]any{"sql": unsafeSQL, "readOnly": false, "confirmDestructive": false})
		st, r := e.post("/api/v1/projects/pg-q/query", string(body), nil)
		if st != 400 || r["error"] != "confirmation_required" {
			t.Fatalf("expected confirmation_required for %q, got %d %v", unsafeSQL, st, r)
		}
	}

	// 8. Sensitive literals are redacted in recorded query history
	st, r := e.post("/api/v1/projects/pg-q/query", `{"sql":"SELECT 1 AS val -- PASSWORD 'synthetic-secret'","readOnly":true}`, nil)
	if st != 200 || r["ok"] != true {
		t.Fatalf("expected redacted query to succeed, got %d %v", st, r)
	}
	hMap, _ := r["history"].(map[string]any)
	if sqlHist, _ := hMap["sql"].(string); strings.Contains(sqlHist, "synthetic-secret") || !strings.Contains(sqlHist, "[REDACTED]") {
		t.Fatalf("expected sensitive literal redacted in history, got %q", sqlHist)
	}
}
