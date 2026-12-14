package httpapi_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

func TestMigrationRoutesRequireSessionAndCSRF(t *testing.T) {
	e, _ := newSandboxEnv(t)
	for _, call := range [][2]string{
		{"GET", "/api/v1/projects/p1/migrations"},
		{"POST", "/api/v1/projects/p1/publish"},
		{"POST", "/api/v1/projects/p1/migrations/m1/rollback"},
	} {
		body := ""
		if call[0] != "GET" {
			body = "{}"
		}
		if r := e.apiCall(call[0], call[1], body, map[string]string{"Origin": issuer}); r.StatusCode != 401 {
			t.Errorf("%s %s without session: %d, want 401", call[0], call[1], r.StatusCode)
		}
	}

	e.signedIn()
	for _, path := range []string{"/api/v1/projects/p1/publish", "/api/v1/projects/p1/migrations/m1/rollback"} {
		if r := e.apiCall("POST", path, "{}", map[string]string{"Origin": "https://evil.example"}); r.StatusCode != 403 {
			t.Errorf("%s foreign Origin: %d, want 403", path, r.StatusCode)
		}
		if r := e.do("POST", path, nil, map[string]string{"Origin": issuer}); r.StatusCode != 415 {
			t.Errorf("%s non-JSON: %d, want 415", path, r.StatusCode)
		}
	}
}

func TestPublishJournalAndRollbackLifecycle(t *testing.T) {
	e, fake := newSandboxEnv(t)
	e.signedIn()

	projBody := `{"id":"shared-pg","name":"Shared Postgres","description":"","kind":"database","stackId":"postgres","colorId":"green","schemas":["public","billing"],"database":{"engine":"postgres","host":"shared-postgres","port":5432,"database":"shared","username":"postgres","ssl":{"mode":"disable","files":{},"trustServerCertificate":false,"hostNameInCertificate":"","serverDn":""}},"updatedAt":1000,"elements":[{"id":"e1","name":"Invoice","kind":"entity","schema":"billing","isStatic":false,"deleteMode":"hard","trackTimes":false,"attributes":[],"records":[]}]}`
	if r := e.apiCall("POST", "/api/v1/projects", projBody, map[string]string{"Origin": issuer}); r.StatusCode != 201 {
		t.Fatalf("create project: %d %s", r.StatusCode, readBody(r))
	}

	// Preview destructive sync -> confirmation_required when executing without confirmDestructive.
	fake.dataRes = projectdb.DataResult{
		OK:      true,
		Applied: true,
		Message: "Applied 1 schema change.",
		Statements: []projectdb.Statement{
			{Schema: "billing", Table: "Invoice", Action: "drop table", Destructive: true, SQL: `DROP TABLE "billing"."Invoice"`, DownSQL: `CREATE TABLE "billing"."Invoice" ("Id" bigint PRIMARY KEY)`},
		},
	}
	status, res := e.post("/api/v1/projects/shared-pg/publish", `{"dryRun":true}`, nil)
	if status != 200 || res["hasChanges"] != true || res["hasDestructive"] != true {
		t.Fatalf("dryRun publish: %d %v", status, res)
	}
	fp, _ := res["planFingerprint"].(string)
	if fp == "" {
		t.Fatalf("expected planFingerprint in dryRun response: %v", res)
	}

	// Missing fingerprint on real publish with changes must fail 400 plan_fingerprint_required.
	status, res = e.post("/api/v1/projects/shared-pg/publish", `{"dryRun":false,"confirmDestructive":true}`, nil)
	if status != 400 || res["error"] != "plan_fingerprint_required" {
		t.Fatalf("expected plan_fingerprint_required, got %d %v", status, res)
	}

	status, res = e.post("/api/v1/projects/shared-pg/publish", `{"dryRun":false,"confirmDestructive":false,"planFingerprint":"`+fp+`"}`, nil)
	if status != 400 || res["error"] != "confirmation_required" {
		t.Fatalf("expected confirmation_required, got %d %v", status, res)
	}

	// Real publish with confirmation + approved fingerprint -> creates v1 migration journal.
	status, res = e.post("/api/v1/projects/shared-pg/publish", `{"dryRun":false,"confirmDestructive":true,"planFingerprint":"`+fp+`"}`, nil)
	if status != 200 || res["applied"] != true {
		t.Fatalf("real publish: %d %v", status, res)
	}

	listResp := e.apiCall("GET", "/api/v1/projects/shared-pg/migrations", "", nil)
	var migrations []map[string]any
	if err := json.Unmarshal([]byte(readBody(listResp)), &migrations); err != nil || len(migrations) != 1 {
		t.Fatalf("list migrations: %d %v %s", listResp.StatusCode, err, readBody(listResp))
	}
	mid, _ := migrations[0]["id"].(string)
	if mid == "" || migrations[0]["status"] != "applied" {
		t.Fatalf("unexpected migration entry: %+v", migrations[0])
	}

	// Rollback dry-run, then real rollback.
	status, res = e.post("/api/v1/projects/shared-pg/migrations/"+mid+"/rollback", `{"dryRun":true,"restoreModel":false}`, nil)
	if status != 200 || res["rolledBack"] != false {
		t.Fatalf("rollback dryRun: %d %v", status, res)
	}
	status, res = e.post("/api/v1/projects/shared-pg/migrations/"+mid+"/rollback", `{"dryRun":false,"restoreModel":false}`, nil)
	if status != 200 || res["rolledBack"] != true {
		t.Fatalf("real rollback: %d %v", status, res)
	}

	// Second rollback is refused (409 not_applied).
	status, res = e.post("/api/v1/projects/shared-pg/migrations/"+mid+"/rollback", `{"dryRun":false,"restoreModel":false}`, nil)
	if status != 409 || !strings.Contains(readBody(e.apiCall("POST", "/api/v1/projects/shared-pg/migrations/"+mid+"/rollback", `{"dryRun":false}`, map[string]string{"Origin": issuer})), "not_applied") {
		t.Fatalf("second rollback: %d %v", status, res)
	}
}
