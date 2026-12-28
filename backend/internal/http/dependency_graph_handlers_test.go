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
	// Audit without consent -> 400 consent_required, and no audit record created.
	auditNoConsent := e.apiCall(http.MethodPost, "/api/v1/projects/hc-deps-1/dependencies/audits", `{"revision":2,"confirm":false}`, sameOrigin)
	if auditNoConsent.StatusCode != http.StatusBadRequest || !strings.Contains(readBody(auditNoConsent), "consent_required") {
		t.Fatalf("expected consent_required, got %d", auditNoConsent.StatusCode)
	}
	// With consent but no eligible public coordinates -> 422, never a fake clean result.
	auditNoEligible := e.apiCall(http.MethodPost, "/api/v1/projects/hc-deps-1/dependencies/audits", `{"revision":2,"confirm":true}`, sameOrigin)
	if auditNoEligible.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(readBody(auditNoEligible), "no_eligible_coordinates") {
		t.Fatalf("expected no_eligible_coordinates, got %d %s", auditNoEligible.StatusCode, readBody(auditNoEligible))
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
