package httpapi_test

import (
	"net/http"
	"strings"
	"testing"
)

func TestDependencyOperationAPIAuthCSRFValidationAndRoutes(t *testing.T) {
	e, fake := newSandboxEnv(t)
	// Unauthenticated reads/writes are rejected before the sandbox.
	if r := e.apiCall("GET", "/api/v1/dependencies/operations", "", nil); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("list without session: %d", r.StatusCode)
	}
	if r := e.apiCall("POST", "/api/v1/dependencies/operations", `{"kind":"connector","targetId":"sqlite","action":"install"}`, map[string]string{"Origin": issuer, "Content-Type": "application/json"}); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("start without session: %d", r.StatusCode)
	}
	e.signedIn()
	// CSRF / content-type guards.
	for _, hdr := range []map[string]string{
		{"Origin": "https://evil.example", "Content-Type": "application/json"},
		{"Origin": issuer, "Sec-Fetch-Site": "cross-site", "Content-Type": "application/json"},
		{"Origin": issuer, "Content-Type": "text/plain"},
	} {
		if r := e.apiCall("POST", "/api/v1/dependencies/operations", `{"kind":"connector","targetId":"sqlite","action":"install"}`, hdr); r.StatusCode != http.StatusForbidden && r.StatusCode != http.StatusUnsupportedMediaType {
			t.Fatalf("forged request accepted: %d %s", r.StatusCode, readBody(r))
		}
	}
	if r := e.apiCall("POST", "/api/v1/dependencies/operations", `{bad`, map[string]string{"Origin": issuer, "Content-Type": "application/json"}); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid JSON: %d %s", r.StatusCode, readBody(r))
	}
	// Accepted async operation returns 202 + operation id + Location.
	r := e.apiCall("POST", "/api/v1/dependencies/operations", `{"kind":"connector","targetId":"sqlite","action":"install"}`, map[string]string{"Origin": issuer, "Content-Type": "application/json"})
	if r.StatusCode != http.StatusAccepted || r.Header.Get("Location") != "/api/v1/dependencies/operations/op-fake" {
		t.Fatalf("start operation: %d %s location=%q", r.StatusCode, readBody(r), r.Header.Get("Location"))
	}
	if body := readBody(r); !strings.Contains(body, `"id":"op-fake"`) || !strings.Contains(body, `"status":"queued"`) {
		t.Fatalf("unexpected operation body: %s", body)
	}
	list := e.apiCall("GET", "/api/v1/dependencies/operations?kind=connector", "", nil)
	if list.StatusCode != http.StatusOK || strings.TrimSpace(readBody(list)) != "[]" {
		t.Fatalf("list operations: %d %s", list.StatusCode, readBody(list))
	}
	get := e.apiCall("GET", "/api/v1/dependencies/operations/op-fake?after=3", "", nil)
	if get.StatusCode != http.StatusOK || !strings.Contains(readBody(get), `"id":"op-fake"`) {
		t.Fatalf("get operation: %d %s", get.StatusCode, readBody(get))
	}
	if bad := e.apiCall("GET", "/api/v1/dependencies/operations/op-fake?after=-1", "", nil); bad.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid cursor: %d", bad.StatusCode)
	}
	retry := e.apiCall("POST", "/api/v1/dependencies/operations/op-fake/retry", `{}`, map[string]string{"Origin": issuer, "Content-Type": "application/json"})
	if retry.StatusCode != http.StatusAccepted || retry.Header.Get("Location") == "" {
		t.Fatalf("retry operation: %d %s", retry.StatusCode, readBody(retry))
	}
	if len(fake.installs)+len(fake.skips)+len(fake.tests)+len(fake.datas) != 0 {
		t.Fatal("operation HTTP API must not touch legacy sandbox installer methods directly")
	}
}
