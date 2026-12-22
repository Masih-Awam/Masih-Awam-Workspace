package httpapi_test

import (
	"encoding/json"
	"strings"
	"testing"
)

func sampleProjectJSON(id, name, kind, stackID, frameworkID, extra string) string {
	fw := ""
	if frameworkID != "" {
		fw = `,"frameworkId":"` + frameworkID + `"`
	}
	return `{"id":"` + id + `","name":"` + name + `","description":"Desc","kind":"` + kind + `","stackId":"` + stackID + `"` + fw + `,"colorId":"amber","updatedAt":1000,"elements":[]` + extra + `}`
}

func TestProjectRoutesRequireSession(t *testing.T) {
	e, _ := newSandboxEnv(t)
	for _, call := range [][2]string{
		{"GET", "/api/v1/projects"},
		{"POST", "/api/v1/projects"},
		{"GET", "/api/v1/projects/p1"},
		{"PUT", "/api/v1/projects/p1"},
		{"DELETE", "/api/v1/projects/p1"},
	} {
		body := ""
		if call[0] != "GET" {
			body = "{}"
		}
		if r := e.apiCall(call[0], call[1], body, map[string]string{"Origin": issuer}); r.StatusCode != 401 {
			t.Errorf("%s %s without session: %d, want 401", call[0], call[1], r.StatusCode)
		}
	}
}

func TestProjectMutationsRefuseForgeries(t *testing.T) {
	e, _ := newSandboxEnv(t)
	e.signedIn()
	for _, call := range [][2]string{
		{"POST", "/api/v1/projects"},
		{"PUT", "/api/v1/projects/p1"},
		{"DELETE", "/api/v1/projects/p1"},
	} {
		if r := e.apiCall(call[0], call[1], "{}", map[string]string{"Origin": "https://evil.example"}); r.StatusCode != 403 {
			t.Errorf("%s %s foreign Origin: %d, want 403", call[0], call[1], r.StatusCode)
		}
		if r := e.apiCall(call[0], call[1], "{}", map[string]string{"Sec-Fetch-Site": "cross-site"}); r.StatusCode != 403 {
			t.Errorf("%s %s cross-site: %d, want 403", call[0], call[1], r.StatusCode)
		}
		if r := e.do(call[0], call[1], nil, map[string]string{"Origin": issuer}); r.StatusCode != 415 {
			t.Errorf("%s %s non-JSON: %d, want 415", call[0], call[1], r.StatusCode)
		}
	}
}

func TestProjectCRUDLifecycleAndSandboxCleanup(t *testing.T) {
	e, fake := newSandboxEnv(t)
	e.signedIn()

	r := e.apiCall("GET", "/api/v1/projects", "", nil)
	if r.StatusCode != 200 || strings.TrimSpace(readBody(r)) != "[]" {
		t.Fatalf("initial list: %d %s", r.StatusCode, readBody(r))
	}

	body := sampleProjectJSON("proj-react", "  My Portal  ", "frontend", "react", "", "")
	created := e.apiCall("POST", "/api/v1/projects", body, map[string]string{"Origin": issuer})
	if created.StatusCode != 201 {
		t.Fatalf("create: %d %s", created.StatusCode, readBody(created))
	}

	listResp := e.apiCall("GET", "/api/v1/projects", "", nil)
	var list []map[string]any
	if err := json.Unmarshal([]byte(readBody(listResp)), &list); err != nil || len(list) != 1 || list[0]["name"] != "My Portal" {
		t.Fatalf("list after create: %d %v %v", listResp.StatusCode, list, err)
	}

	got := e.apiCall("GET", "/api/v1/projects/proj-react", "", nil)
	if got.StatusCode != 200 || !strings.Contains(readBody(got), `"proj-react"`) {
		t.Fatalf("get: %d %s", got.StatusCode, readBody(got))
	}

	// Update with a payload larger than 64 KiB (the default non-project body limit).
	largeLogo := strings.Repeat("a", 90*1024)
	updatedBody := sampleProjectJSON("proj-react", "Renamed Portal", "frontend", "react", "", `,"logo":"`+largeLogo+`"`)
	updated := e.apiCall("PUT", "/api/v1/projects/proj-react", updatedBody, map[string]string{"Origin": issuer})
	if updated.StatusCode != 200 || !strings.Contains(readBody(updated), `"Renamed Portal"`) {
		t.Fatalf("update large body: %d %s", updated.StatusCode, readBody(updated))
	}

	del := e.apiCall("DELETE", "/api/v1/projects/proj-react", "{}", map[string]string{"Origin": issuer})
	if del.StatusCode != 204 {
		t.Fatalf("delete: %d", del.StatusCode)
	}
	if len(fake.forgot) != 1 || fake.forgot[0] != "proj-react" {
		t.Fatalf("expected sandbox connection cleanup for proj-react, got %v", fake.forgot)
	}

	afterDel := e.apiCall("GET", "/api/v1/projects/proj-react", "", nil)
	if afterDel.StatusCode != 404 {
		t.Fatalf("get after delete: %d, want 404", afterDel.StatusCode)
	}
}

func TestProjectValidationAndStackAvailability(t *testing.T) {
	e, _ := newSandboxEnv(t)
	e.signedIn()

	validCases := []string{
		sampleProjectJSON("fe-react", "FE", "frontend", "react", "", ""),
		sampleProjectJSON("be-express", "BE1", "backend", "nodejs", "express", ""),
		sampleProjectJSON("be-fastify", "BE2", "backend", "nodejs", "fastify", ""),
		sampleProjectJSON("be-nestjs", "BE3", "backend", "nodejs", "nestjs", ""),
		sampleProjectJSON("be-hapi", "BE4", "backend", "nodejs", "hapi", ""),
		sampleProjectJSON("db-sqlite", "DB1", "database", "sqlite", "", ""),
		sampleProjectJSON("db-pg", "DB2", "database", "postgres", "", ""),
		sampleProjectJSON("db-mysql", "DB3", "database", "mysql", "", ""),
		sampleProjectJSON("db-mariadb", "DB4", "database", "mariadb", "", ""),
		sampleProjectJSON("fs-next", "Next", "fullstack", "nextjs", "", ""),
	}
	for _, payload := range validCases {
		if r := e.apiCall("POST", "/api/v1/projects", payload, map[string]string{"Origin": issuer}); r.StatusCode != 201 {
			t.Errorf("valid project rejected: %d %s", r.StatusCode, readBody(r))
		}
	}

	unsupportedCases := []string{
		sampleProjectJSON("fe-vue", "Vue", "frontend", "vue", "", ""),
		sampleProjectJSON("be-go", "Go", "backend", "go", "fiber", ""),
		sampleProjectJSON("fs-nuxt", "Nuxt", "fullstack", "nuxt", "", ""),
		sampleProjectJSON("ds-tw", "DS", "design", "tailwind", "", ""),
		sampleProjectJSON("db-oracle", "Oracle", "database", "oracle", "", ""),
	}
	for _, payload := range unsupportedCases {
		r := e.apiCall("POST", "/api/v1/projects", payload, map[string]string{"Origin": issuer})
		if r.StatusCode != 400 || !strings.Contains(readBody(r), "unsupported_stack") {
			t.Errorf("unsupported stack should be 400 unsupported_stack: %d %s", r.StatusCode, readBody(r))
		}
	}

	// Bad ID and empty name.
	if r := e.apiCall("POST", "/api/v1/projects", sampleProjectJSON("../bad", "Bad", "frontend", "react", "", ""), map[string]string{"Origin": issuer}); r.StatusCode != 400 {
		t.Errorf("bad id: %d, want 400", r.StatusCode)
	}
	if r := e.apiCall("POST", "/api/v1/projects", sampleProjectJSON("ok-id", "   ", "frontend", "react", "", ""), map[string]string{"Origin": issuer}); r.StatusCode != 400 {
		t.Errorf("empty name: %d, want 400", r.StatusCode)
	}

	// Non-project endpoints keep the 64 KiB body limit.
	huge := `{"email":"` + strings.Repeat("a", 70*1024) + `","password":"pw"}`
	if r := e.apiCall("POST", "/api/v1/login", huge, map[string]string{"Origin": issuer}); r.StatusCode != 413 {
		t.Errorf("non-project body > 64KB: %d, want 413", r.StatusCode)
	}
}
