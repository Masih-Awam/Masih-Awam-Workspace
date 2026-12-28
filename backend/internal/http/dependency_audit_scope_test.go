package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdeps"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

type auditScopePayload struct {
	ID            string            `json:"id"`
	ProjectID     string            `json:"projectId"`
	Revision      int64             `json:"revision"`
	TreeDigest    string            `json:"treeDigest"`
	SnapshotID    string            `json:"snapshotId"`
	RootID        string            `json:"rootId"`
	Scope         string            `json:"scope"`
	ScopeDigest   string            `json:"scopeDigest"`
	Status        string            `json:"status"`
	AuditComplete bool              `json:"auditComplete"`
	FindingCount  int               `json:"findingCount"`
	Findings      []json.RawMessage `json:"findings"`
	Queried       int               `json:"queried"`
	Succeeded     int               `json:"succeeded"`
	Skipped       int               `json:"skipped"`
	Failed        int               `json:"failed"`
	Eligible      int               `json:"eligible"`
}

type auditScopePreviewPayload struct {
	ProjectID   string `json:"projectId"`
	Revision    int64  `json:"revision"`
	TreeDigest  string `json:"treeDigest"`
	SnapshotID  string `json:"snapshotId"`
	RootID      string `json:"rootId"`
	Scope       string `json:"scope"`
	ScopeDigest string `json:"scopeDigest"`
	Eligible    int    `json:"eligible"`
}

type auditScopeSummaryPayload struct {
	Revision int64 `json:"revision"`
	Roots    []struct {
		RootID string `json:"rootId"`
	} `json:"roots"`
	List []struct {
		InstanceID string `json:"instanceId"`
		Name       string `json:"name"`
	} `json:"list"`
	Audit          *auditScopePayload `json:"audit"`
	ConsentPreview *struct {
		Eligible    int    `json:"eligible"`
		ScopeDigest string `json:"scopeDigest"`
	} `json:"consentPreview"`
}

func TestHighCodeAuditScopeBindingAndRootIsolation(t *testing.T) {
	dir := t.TempDir()
	projStore, err := store.NewFileProjectStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	var queryCount atomic.Int32
	osvServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/querybatch" {
			http.NotFound(w, r)
			return
		}
		queryCount.Add(1)
		var body struct {
			Queries []json.RawMessage `json:"queries"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		results := make([]map[string]any, len(body.Queries))
		for i := range results {
			results[i] = map[string]any{}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"results": results})
	}))
	defer osvServer.Close()

	srcSvc := sourcefiles.NewService(dir, nil)
	depsSvc := projectdeps.NewService(srcSvc, dir,
		projectdeps.WithOSVClient(projectdeps.NewOSVClientWithBaseURL(osvServer.URL)))
	e := newEnv(t, httpapi.Options{Projects: projStore, ProjectsDir: dir, ProjectDeps: depsSvc})
	e.signedIn()
	headers := map[string]string{"Origin": issuer, "Content-Type": "application/json"}

	projectID := "hc-audit-scope"
	createBody := `{"id":"` + projectID + `","name":"HC Audit Scope","kind":"general","stackId":"blank","authoringMode":"highcode","colorId":"green","elements":[]}`
	if r := e.apiCall(http.MethodPost, "/api/v1/projects", createBody, headers); r.StatusCode != http.StatusCreated {
		t.Fatalf("create project: %d %s", r.StatusCode, readBody(r))
	}
	type changeOp struct {
		Op      string `json:"op"`
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	changeset := struct {
		ExpectedRevision int64      `json:"expectedRevision"`
		Message          string     `json:"message"`
		Ops              []changeOp `json:"ops"`
	}{
		ExpectedRevision: 1,
		Message:          "add two roots with equal eligible coordinate counts",
		Ops: []changeOp{
			{Op: "upsert", Path: "package.json", Content: `{"name":"root-app","dependencies":{"pkg-a":"^1.0.0"}}`},
			{Op: "upsert", Path: "package-lock.json", Content: `{"lockfileVersion":3,"packages":{"node_modules/pkg-a":{"version":"1.0.0","resolved":"https://registry.npmjs.org/pkg-a/-/pkg-a-1.0.0.tgz"}}}`},
			{Op: "upsert", Path: "svc/package.json", Content: `{"name":"svc-app","dependencies":{"pkg-b":"^1.0.0"}}`},
			{Op: "upsert", Path: "svc/package-lock.json", Content: `{"lockfileVersion":3,"packages":{"node_modules/pkg-b":{"version":"1.0.0","resolved":"https://registry.npmjs.org/pkg-b/-/pkg-b-1.0.0.tgz"}}}`},
		},
	}
	opsRaw, err := json.Marshal(changeset)
	if err != nil {
		t.Fatal(err)
	}
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/"+projectID+"/files/changeset", string(opsRaw), headers); r.StatusCode != http.StatusOK {
		t.Fatalf("apply changeset: %d %s", r.StatusCode, readBody(r))
	}

	rootA := "npm:."
	rootB := "npm:svc"
	getPreview := func(rootID string) auditScopePreviewPayload {
		t.Helper()
		path := "/api/v1/projects/" + projectID + "/dependencies/audit-preview?revision=2"
		if rootID != "" {
			path += "&rootId=" + url.QueryEscape(rootID)
		}
		res := e.apiCall(http.MethodGet, path, "", nil)
		if res.StatusCode != http.StatusOK {
			t.Fatalf("preview root=%q failed: %d %s", rootID, res.StatusCode, readBody(res))
		}
		var out auditScopePreviewPayload
		if err := json.Unmarshal([]byte(readBody(res)), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	previewA := getPreview(rootA)
	previewB := getPreview(rootB)
	previewAll := getPreview("")
	if previewA.Revision != 2 || previewA.Scope != "all_eligible" || previewA.RootID != rootA || previewA.Eligible != 1 || previewA.ScopeDigest == "" {
		t.Fatalf("unexpected root A preview: %+v", previewA)
	}
	if previewB.Revision != 2 || previewB.Scope != "all_eligible" || previewB.RootID != rootB || previewB.Eligible != 1 || previewB.ScopeDigest == "" {
		t.Fatalf("unexpected root B preview: %+v", previewB)
	}
	if previewAll.RootID != "" || previewAll.Eligible != 2 || previewAll.ScopeDigest == "" {
		t.Fatalf("unexpected all-roots preview: %+v", previewAll)
	}
	if previewA.ScopeDigest == previewB.ScopeDigest || previewA.ScopeDigest == previewAll.ScopeDigest || previewB.ScopeDigest == previewAll.ScopeDigest {
		t.Fatalf("expected distinct scope digests: A=%q B=%q all=%q", previewA.ScopeDigest, previewB.ScopeDigest, previewAll.ScopeDigest)
	}

	consentBody, err := json.Marshal(map[string]any{
		"revision": previewA.Revision, "rootId": rootA, "scope": previewA.Scope,
		"eligibleCount": previewA.Eligible, "scopeDigest": previewA.ScopeDigest,
	})
	if err != nil {
		t.Fatal(err)
	}
	consentRes := e.apiCall(http.MethodPost, "/api/v1/projects/"+projectID+"/dependencies/audit-consents", string(consentBody), headers)
	if consentRes.StatusCode != http.StatusCreated {
		t.Fatalf("create consent: %d %s", consentRes.StatusCode, readBody(consentRes))
	}
	var consent struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(readBody(consentRes)), &consent); err != nil || consent.ID == "" {
		t.Fatalf("decode consent: %v %+v", err, consent)
	}

	startBody, err := json.Marshal(map[string]any{
		"consentId": consent.ID, "revision": 2, "rootId": rootA, "confirm": true,
	})
	if err != nil {
		t.Fatal(err)
	}
	startRes := e.apiCall(http.MethodPost, "/api/v1/projects/"+projectID+"/dependencies/audits", string(startBody), headers)
	if startRes.StatusCode != http.StatusAccepted {
		t.Fatalf("start root A audit: %d %s", startRes.StatusCode, readBody(startRes))
	}
	var started auditScopePayload
	if err := json.Unmarshal([]byte(readBody(startRes)), &started); err != nil || started.ID == "" {
		t.Fatalf("decode started audit: %v %+v", err, started)
	}
	if started.RootID != rootA || started.Scope != "all_eligible" || started.ScopeDigest != previewA.ScopeDigest || started.Revision != 2 {
		t.Fatalf("started audit missing scope metadata: %+v", started)
	}

	var final auditScopePayload
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		res := e.apiCall(http.MethodGet, "/api/v1/projects/"+projectID+"/dependencies/audits/"+started.ID, "", nil)
		if res.StatusCode != http.StatusOK {
			t.Fatalf("get audit: %d %s", res.StatusCode, readBody(res))
		}
		if err := json.Unmarshal([]byte(readBody(res)), &final); err != nil {
			t.Fatal(err)
		}
		if final.Status != "scanning" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if final.ID == "" || final.Status != "completed" || !final.AuditComplete || final.FindingCount != 0 || len(final.Findings) != 0 {
		t.Fatalf("expected completed clean audit, got %+v", final)
	}
	if final.RootID != rootA || final.Scope != "all_eligible" || final.ScopeDigest != previewA.ScopeDigest ||
		final.Revision != 2 || final.TreeDigest != previewA.TreeDigest || final.SnapshotID != previewA.SnapshotID {
		t.Fatalf("completed audit scope metadata mismatch: %+v", final)
	}
	if final.Queried != 1 || final.Succeeded != 1 || final.Failed != 0 || final.Skipped != 0 || final.Eligible != 1 {
		t.Fatalf("unexpected clean audit counters: %+v", final)
	}
	if got := queryCount.Load(); got != 1 {
		t.Fatalf("expected exactly one OSV querybatch request, got %d", got)
	}

	getSummary := func(rootID string) auditScopeSummaryPayload {
		t.Helper()
		path := "/api/v1/projects/" + projectID + "/dependencies?revision=2"
		if rootID != "" {
			path += "&rootId=" + url.QueryEscape(rootID)
		}
		res := e.apiCall(http.MethodGet, path, "", nil)
		if res.StatusCode != http.StatusOK {
			t.Fatalf("summary root=%q failed: %d %s", rootID, res.StatusCode, readBody(res))
		}
		var out auditScopeSummaryPayload
		if err := json.Unmarshal([]byte(readBody(res)), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	summaryA := getSummary(rootA)
	if summaryA.Audit == nil {
		t.Fatalf("root A summary missing attached audit: %+v", summaryA)
	}
	if summaryA.Audit.ID != final.ID || summaryA.Audit.Status != "completed" || !summaryA.Audit.AuditComplete ||
		summaryA.Audit.FindingCount != 0 || summaryA.Audit.RootID != rootA ||
		summaryA.Audit.Scope != "all_eligible" || summaryA.Audit.ScopeDigest != previewA.ScopeDigest {
		t.Fatalf("root A summary attached unexpected audit: %+v", summaryA.Audit)
	}
	if len(summaryA.List) == 0 {
		t.Fatalf("root A summary missing dependency list: %+v", summaryA)
	}
	if summaryA.ConsentPreview == nil || summaryA.ConsentPreview.ScopeDigest != previewA.ScopeDigest || summaryA.ConsentPreview.Eligible != 1 {
		t.Fatalf("root A summary consent preview mismatch: %+v", summaryA.ConsentPreview)
	}

	summaryB := getSummary(rootB)
	if summaryB.Audit != nil {
		t.Fatalf("root B with same eligible count must not attach root A audit: %+v", summaryB.Audit)
	}
	if len(summaryB.Roots) != 1 || summaryB.Roots[0].RootID != rootB {
		t.Fatalf("root B summary returned unexpected roots: %+v", summaryB.Roots)
	}
	if summaryB.ConsentPreview == nil || summaryB.ConsentPreview.ScopeDigest != previewB.ScopeDigest || summaryB.ConsentPreview.Eligible != 1 {
		t.Fatalf("root B summary consent preview mismatch: %+v", summaryB.ConsentPreview)
	}

	summaryAll := getSummary("")
	if summaryAll.Audit != nil {
		t.Fatalf("all-roots summary must not attach root A audit: %+v", summaryAll.Audit)
	}
	if len(summaryAll.Roots) != 2 {
		t.Fatalf("all-roots summary expected two roots, got %+v", summaryAll.Roots)
	}
	if summaryAll.ConsentPreview == nil || summaryAll.ConsentPreview.ScopeDigest != previewAll.ScopeDigest || summaryAll.ConsentPreview.Eligible != 2 {
		t.Fatalf("all-roots summary consent preview mismatch: %+v", summaryAll.ConsentPreview)
	}

	// Repeated reads and root switches are local-only and never call OSV or attach the wrong scope.
	for _, rootID := range []string{rootB, rootA, "", rootA, "", rootB} {
		summary := getSummary(rootID)
		if rootID == rootA {
			if summary.Audit == nil || summary.Audit.ID != final.ID || summary.Audit.RootID != rootA || summary.Audit.ScopeDigest != previewA.ScopeDigest || summary.Audit.Status != "completed" {
				t.Fatalf("repeated root A summary lost matching audit: %+v", summary.Audit)
			}
		} else if summary.Audit != nil {
			t.Fatalf("summary root=%q must stay without audit on repeated read: %+v", rootID, summary.Audit)
		}
	}
	if got := queryCount.Load(); got != 1 {
		t.Fatalf("repeated summary reads/root switches must not trigger OSV, expected 1 query got %d", got)
	}
}
