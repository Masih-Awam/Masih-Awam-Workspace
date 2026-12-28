package httpapi_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

func TestHighCodeDependencyHTTPRoutesAndGuards(t *testing.T) {
	dir := t.TempDir()
	projStore, err := store.NewFileProjectStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	e := newEnv(t, httpapi.Options{Projects: projStore, ProjectsDir: dir})
	e.signedIn()
	sameOrigin := map[string]string{"Origin": issuer, "Content-Type": "application/json"}

	body := `{"id":"hc-deps-1","name":"HC Deps","kind":"general","stackId":"blank","authoringMode":"highcode","colorId":"green","elements":[]}`
	if r := e.apiCall(http.MethodPost, "/api/v1/projects", body, sameOrigin); r.StatusCode != http.StatusCreated {
		t.Fatalf("create high-code project: %d", r.StatusCode)
	}
	// Add a private/file dependency manifest only so the project has no eligible public OSV coordinates.
	ops := `{"expectedRevision":1,"message":"add manifests","ops":[
		{"op":"upsert","path":"package.json","content":"{\"name\":\"demo\",\"dependencies\":{\"local-lib\":\"file:../local\"}}"},
		{"op":"upsert","path":"package-lock.json","content":"{\"lockfileVersion\":3,\"packages\":{\"node_modules/local-lib\":{\"version\":\"1.0.0\",\"resolved\":\"file:../local\"}}}"},
		{"op":"upsert","path":"go.mod","content":"module example.com/demo\n\ngo 1.24\n\nrequire golang.org/x/text v0.14.0\n"}
	]}`
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/hc-deps-1/files/changeset", ops, sameOrigin); r.StatusCode != http.StatusOK {
		t.Fatalf("apply changeset: %d %s", r.StatusCode, readBody(r))
	}

	// GET summary returns normalized graph + consent preview without any network scan.
	summaryRes := e.apiCall(http.MethodGet, "/api/v1/projects/hc-deps-1/dependencies?revision=2", "", nil)
	if summaryRes.StatusCode != http.StatusOK {
		t.Fatalf("summary: %d %s", summaryRes.StatusCode, readBody(summaryRes))
	}
	var summary struct {
		SchemaVersion  string `json:"schemaVersion"`
		Revision       int64  `json:"revision"`
		TreeDigest     string `json:"treeDigest"`
		Audit          any    `json:"audit"`
		ConsentPreview struct {
			Eligible   int `json:"eligible"`
			Exclusions []struct {
				Reason string `json:"reason"`
			} `json:"exclusions"`
		} `json:"consentPreview"`
		Roots []struct {
			Ecosystem string `json:"ecosystem"`
			RootID    string `json:"rootId"`
		} `json:"roots"`
		Counts struct {
			Instances  int `json:"instances"`
			Unresolved int `json:"unresolved"`
		} `json:"counts"`
		List []map[string]any `json:"list"`
	}
	if err := json.Unmarshal([]byte(readBody(summaryRes)), &summary); err != nil {
		t.Fatal(err)
	}
	if summary.SchemaVersion == "" || summary.Revision != 2 || summary.TreeDigest == "" {
		t.Fatalf("missing snapshot metadata: %+v", summary)
	}
	if summary.Audit != nil {
		t.Fatalf("opening summary must not run an audit: %+v", summary.Audit)
	}
	if summary.ConsentPreview.Eligible != 0 {
		t.Fatalf("private/file/go-unresolved coordinates must not be eligible: %+v", summary.ConsentPreview)
	}
	if len(summary.Roots) != 2 || summary.Counts.Unresolved == 0 || len(summary.List) == 0 {
		t.Fatalf("unexpected graph summary: %+v", summary)
	}

	graphRes := e.apiCall(http.MethodGet, "/api/v1/projects/hc-deps-1/dependencies/graph?revision=2", "", nil)
	if graphRes.StatusCode != http.StatusOK {
		t.Fatalf("graph: %d %s", graphRes.StatusCode, readBody(graphRes))
	}
	var graph struct {
		Nodes []struct {
			InstanceID string `json:"instanceId"`
		} `json:"nodes"`
		Coverage struct {
			TotalNodes int `json:"totalNodes"`
		} `json:"coverage"`
	}
	if err := json.Unmarshal([]byte(readBody(graphRes)), &graph); err != nil {
		t.Fatal(err)
	}
	if len(graph.Nodes) == 0 || graph.Coverage.TotalNodes == 0 {
		t.Fatalf("missing graph nodes: %+v", graph)
	}
	// Invalid/unknown node explain -> 404; valid explain works.
	if r := e.apiCall(http.MethodGet, "/api/v1/projects/hc-deps-1/dependencies/explain?revision=2&nodeId=missing", "", nil); r.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for missing node, got %d", r.StatusCode)
	}
	nodeID := graph.Nodes[len(graph.Nodes)-1].InstanceID
	explainRes := e.apiCall(http.MethodGet, "/api/v1/projects/hc-deps-1/dependencies/explain?revision=2&nodeId="+nodeID, "", nil)
	if explainRes.StatusCode != http.StatusOK || !strings.Contains(readBody(explainRes), `"paths"`) {
		t.Fatalf("explain failed: %d", explainRes.StatusCode)
	}
	diffRes := e.apiCall(http.MethodGet, "/api/v1/projects/hc-deps-1/dependencies/diff?from=1&to=2", "", nil)
	if diffRes.StatusCode != http.StatusOK || !strings.Contains(readBody(diffRes), `"added"`) {
		t.Fatalf("diff failed: %d %s", diffRes.StatusCode, readBody(diffRes))
	}
	// Missing from/to -> 400.
	if r := e.apiCall(http.MethodGet, "/api/v1/projects/hc-deps-1/dependencies/diff", "", nil); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing diff revisions, got %d", r.StatusCode)
	}
	// High-Code overrides rejected with RFC 9457 highcode_use_changeset.
	overrideRes := e.apiCall(http.MethodPut, "/api/v1/projects/hc-deps-1/dependencies/overrides", `{"overrides":{"local-lib":"2.0.0"}}`, sameOrigin)
	if overrideRes.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for High-Code overrides, got %d", overrideRes.StatusCode)
	}
	if !strings.Contains(readBody(overrideRes), "highcode_use_changeset") {
		t.Fatal("High-Code override denial must use highcode_use_changeset code")
	}
	// Audit without a server-side consent record -> 400 consent_required even when confirm=true.
	auditNoConsent := e.apiCall(http.MethodPost, "/api/v1/projects/hc-deps-1/dependencies/audits", `{"revision":2,"confirm":true}`, sameOrigin)
	if auditNoConsent.StatusCode != http.StatusBadRequest || !strings.Contains(readBody(auditNoConsent), "consent_required") {
		t.Fatalf("expected consent_required for confirm-only audit, got %d %s", auditNoConsent.StatusCode, readBody(auditNoConsent))
	}
	// Preview on a graph with no eligible public coordinates is accurate and consent creation is rejected.
	previewRes := e.apiCall(http.MethodGet, "/api/v1/projects/hc-deps-1/dependencies/audit-preview?revision=2", "", nil)
	if previewRes.StatusCode != http.StatusOK {
		t.Fatalf("audit preview failed: %d %s", previewRes.StatusCode, readBody(previewRes))
	}
	var preview struct {
		Revision      int64  `json:"revision"`
		Scope         string `json:"scope"`
		ScopeDigest   string `json:"scopeDigest"`
		Eligible      int    `json:"eligible"`
		Coordinates   []any  `json:"coordinates"`
		Page          int    `json:"page"`
		PageSize      int    `json:"pageSize"`
		ExcludedCount int    `json:"excludedCount"`
	}
	if err := json.Unmarshal([]byte(readBody(previewRes)), &preview); err != nil {
		t.Fatal(err)
	}
	if preview.Revision != 2 || preview.Scope != "all_eligible" || preview.ScopeDigest == "" || preview.Eligible != 0 || len(preview.Coordinates) != 0 || preview.PageSize != 50 {
		t.Fatalf("unexpected preview: %+v", preview)
	}
	if r := e.apiCall(http.MethodGet, "/api/v1/projects/hc-deps-1/dependencies/audit-preview?revision=2&cursor=2", "", nil); r.StatusCode != http.StatusBadRequest || !strings.Contains(readBody(r), "invalid_cursor") {
		t.Fatalf("expected 400 invalid_cursor past empty preview page 1, got %d %s", r.StatusCode, readBody(r))
	}
	noEligibleConsentBody := `{"revision":2,"scope":"all_eligible","eligibleCount":0,"scopeDigest":"` + preview.ScopeDigest + `"}`
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/hc-deps-1/dependencies/audit-consents", noEligibleConsentBody, sameOrigin); r.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(readBody(r), "no_eligible_coordinates") {
		t.Fatalf("expected no_eligible_coordinates for empty consent scope, got %d %s", r.StatusCode, readBody(r))
	}
	// Add a public registry package in r3; consent record binds exact preview scope and rejects stale/revision/coordinate changes.
	ops3 := `{"expectedRevision":2,"message":"add public package","ops":[
		{"op":"upsert","path":"package.json","content":"{\"name\":\"demo\",\"dependencies\":{\"pkg-a\":\"^1.0.0\"}}"},
		{"op":"upsert","path":"package-lock.json","content":"{\"lockfileVersion\":3,\"packages\":{\"node_modules/pkg-a\":{\"version\":\"1.2.0\",\"resolved\":\"https://registry.npmjs.org/pkg-a/-/pkg-a-1.2.0.tgz\"}}}"}
	]}`
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/hc-deps-1/files/changeset", ops3, sameOrigin); r.StatusCode != http.StatusOK {
		t.Fatalf("apply r3 changeset: %d %s", r.StatusCode, readBody(r))
	}
	preview3Res := e.apiCall(http.MethodGet, "/api/v1/projects/hc-deps-1/dependencies/audit-preview?revision=3", "", nil)
	if preview3Res.StatusCode != http.StatusOK {
		t.Fatalf("r3 preview failed: %d %s", preview3Res.StatusCode, readBody(preview3Res))
	}
	var preview3 struct {
		Revision    int64  `json:"revision"`
		Scope       string `json:"scope"`
		ScopeDigest string `json:"scopeDigest"`
		Eligible    int    `json:"eligible"`
		Coordinates []struct {
			Ecosystem string `json:"ecosystem"`
			Name      string `json:"name"`
			Version   string `json:"version"`
		} `json:"coordinates"`
	}
	if err := json.Unmarshal([]byte(readBody(preview3Res)), &preview3); err != nil {
		t.Fatal(err)
	}
	if preview3.Revision != 3 || preview3.Eligible != 1 || len(preview3.Coordinates) != 1 || preview3.Coordinates[0].Name != "pkg-a" || preview3.ScopeDigest == "" {
		t.Fatalf("unexpected r3 preview: %+v", preview3)
	}
	for _, cursor := range []string{"0", "-1", "2", "9223372036854775807", "999999999999999999999999", "abc"} {
		r := e.apiCall(http.MethodGet, "/api/v1/projects/hc-deps-1/dependencies/audit-preview?revision=3&cursor="+cursor, "", nil)
		if r.StatusCode != http.StatusBadRequest || !strings.Contains(readBody(r), "invalid_cursor") {
			t.Fatalf("expected 400 invalid_cursor for preview cursor %q, got %d %s", cursor, r.StatusCode, readBody(r))
		}
	}
	// Stale/mutated digest rejected.
	staleConsent := `{"revision":3,"scope":"all_eligible","eligibleCount":1,"scopeDigest":"wrong-digest"}`
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/hc-deps-1/dependencies/audit-consents", staleConsent, sameOrigin); r.StatusCode != http.StatusConflict || !strings.Contains(readBody(r), "consent_scope_changed") {
		t.Fatalf("expected consent_scope_changed for stale scope, got %d %s", r.StatusCode, readBody(r))
	}
	// Valid user-authorized consent record created through authenticated REST.
	consentBody := `{"revision":3,"scope":"all_eligible","eligibleCount":1,"scopeDigest":"` + preview3.ScopeDigest + `"}`
	consentRes := e.apiCall(http.MethodPost, "/api/v1/projects/hc-deps-1/dependencies/audit-consents", consentBody, sameOrigin)
	if consentRes.StatusCode != http.StatusCreated {
		t.Fatalf("create consent failed: %d %s", consentRes.StatusCode, readBody(consentRes))
	}
	var consent struct {
		ID            string `json:"id"`
		ProjectID     string `json:"projectId"`
		Revision      int64  `json:"revision"`
		Scope         string `json:"scope"`
		EligibleCount int    `json:"eligibleCount"`
		ScopeDigest   string `json:"scopeDigest"`
	}
	if err := json.Unmarshal([]byte(readBody(consentRes)), &consent); err != nil {
		t.Fatal(err)
	}
	if consent.ID == "" || consent.ProjectID != "hc-deps-1" || consent.Revision != 3 || consent.Scope != "all_eligible" || consent.EligibleCount != 1 || consent.ScopeDigest != preview3.ScopeDigest {
		t.Fatalf("unexpected consent record: %+v", consent)
	}
	// Cannot widen/change coordinates at scan start, and old consent cannot be replayed against another revision.
	widenBody := `{"consentId":"` + consent.ID + `","revision":3,"confirm":true,"coordinates":[{"ecosystem":"npm","name":"evil","version":"1.0.0"}]}`
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/hc-deps-1/dependencies/audits", widenBody, sameOrigin); r.StatusCode != http.StatusConflict || !strings.Contains(readBody(r), "consent_scope_changed") {
		t.Fatalf("expected widening rejection, got %d %s", r.StatusCode, readBody(r))
	}
	ops4 := `{"expectedRevision":3,"message":"change version","ops":[
		{"op":"upsert","path":"package-lock.json","content":"{\"lockfileVersion\":3,\"packages\":{\"node_modules/pkg-a\":{\"version\":\"1.3.0\",\"resolved\":\"https://registry.npmjs.org/pkg-a/-/pkg-a-1.3.0.tgz\"}}}"}
	]}`
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/hc-deps-1/files/changeset", ops4, sameOrigin); r.StatusCode != http.StatusOK {
		t.Fatalf("apply r4 changeset: %d %s", r.StatusCode, readBody(r))
	}
	changedScopeBody := `{"consentId":"` + consent.ID + `","revision":4,"confirm":true}`
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/hc-deps-1/dependencies/audits", changedScopeBody, sameOrigin); r.StatusCode != http.StatusConflict || !strings.Contains(readBody(r), "consent_scope_changed") {
		t.Fatalf("expected changed revision/rejection, got %d %s", r.StatusCode, readBody(r))
	}
	// Stale evidence for wrong digest rejected with 409 stale_evidence.
	staleEvidence := `{"projectId":"hc-deps-1","revision":2,"treeDigest":"wrong","manifestPath":"go.mod","ecosystem":"go","collector":{"name":"go"},"command":{"label":"go list"},"go":{"modules":[{"path":"example.com/demo","main":true}],"graph":["example.com/demo@ golang.org/x/text@v0.14.0"]}}`
	evRes := e.apiCall(http.MethodPost, "/api/v1/projects/hc-deps-1/dependencies/evidence", staleEvidence, sameOrigin)
	if evRes.StatusCode != http.StatusConflict || !strings.Contains(readBody(evRes), "stale_evidence") {
		t.Fatalf("expected 409 stale_evidence, got %d %s", evRes.StatusCode, readBody(evRes))
	}
	// Low-Code route still returns legacy report shape (with truthful failure when sandbox not configured).
	lcBody := `{"id":"lc-deps-1","name":"LC Deps","kind":"frontend","stackId":"react","colorId":"blue","elements":[]}`
	if r := e.apiCall(http.MethodPost, "/api/v1/projects", lcBody, sameOrigin); r.StatusCode != http.StatusCreated {
		t.Fatalf("create lowcode: %d", r.StatusCode)
	}
	lcRes := e.apiCall(http.MethodGet, "/api/v1/projects/lc-deps-1/dependencies", "", nil)
	if lcRes.StatusCode != http.StatusServiceUnavailable && lcRes.StatusCode != http.StatusOK {
		t.Fatalf("unexpected lowcode dependencies status: %d %s", lcRes.StatusCode, readBody(lcRes))
	}
	// High-Code normalized endpoints reject Low-Code projects.
	if r := e.apiCall(http.MethodGet, "/api/v1/projects/lc-deps-1/dependencies/graph", "", nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 high-code graph endpoint on lowcode project, got %d", r.StatusCode)
	}
}
