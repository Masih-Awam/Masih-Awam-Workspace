package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdeps"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func TestDependencyHTTPMutationsPublishResourceEventsWithoutSyncOSV(t *testing.T) {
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

	bus := studio.NewEventBus()
	srcSvc := sourcefiles.NewService(dir, nil)
	depsSvc := projectdeps.NewService(srcSvc, dir,
		projectdeps.WithOSVClient(projectdeps.NewOSVClientWithBaseURL(osvServer.URL)))
	e := newEnv(t, httpapi.Options{Projects: projStore, ProjectsDir: dir, ProjectDeps: depsSvc, Events: bus})
	e.signedIn()
	headers := map[string]string{"Origin": issuer, "Content-Type": "application/json"}

	projectID := "hc-dep-events"
	createBody := `{"id":"` + projectID + `","name":"HC Dep Events","kind":"general","stackId":"blank","authoringMode":"highcode","colorId":"green","elements":[]}`
	if r := e.apiCall(http.MethodPost, "/api/v1/projects", createBody, headers); r.StatusCode != http.StatusCreated {
		t.Fatalf("create project: %d %s", r.StatusCode, readBody(r))
	}
	changeset := `{"expectedRevision":1,"message":"add go manifest","ops":[
		{"op":"upsert","path":"go.mod","content":"module example.com/demo\n\ngo 1.24\n\nrequire github.com/google/uuid v1.6.0\n"}
	]}`
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/"+projectID+"/files/changeset", changeset, headers); r.StatusCode != http.StatusOK {
		t.Fatalf("apply changeset: %d %s", r.StatusCode, readBody(r))
	}
	summaryRes := e.apiCall(http.MethodGet, "/api/v1/projects/"+projectID+"/dependencies?revision=2", "", nil)
	if summaryRes.StatusCode != http.StatusOK {
		t.Fatalf("summary: %d %s", summaryRes.StatusCode, readBody(summaryRes))
	}
	var summary struct {
		Revision   int64  `json:"revision"`
		TreeDigest string `json:"treeDigest"`
	}
	if err := json.Unmarshal([]byte(readBody(summaryRes)), &summary); err != nil {
		t.Fatal(err)
	}

	events, cancel := bus.Subscribe(projectID)
	defer cancel()
	nextResourceEvent := func() studio.ProjectEvent {
		t.Helper()
		deadline := time.After(3 * time.Second)
		for {
			select {
			case evt := <-events:
				if evt.Type != "resource.updated" || evt.Resource != "dependencies" || evt.ProjectID != projectID || evt.Source != "http" {
					t.Fatalf("unexpected event: %+v", evt)
				}
				return evt
			case <-deadline:
				t.Fatal("timed out waiting for resource.updated event")
				return studio.ProjectEvent{}
			}
		}
	}
	expectNoEvent := func() {
		t.Helper()
		select {
		case evt := <-events:
			t.Fatalf("unexpected event: %+v", evt)
		case <-time.After(50 * time.Millisecond):
		}
	}

	evidenceBody := map[string]any{
		"schemaVersion": "1",
		"projectId":     projectID,
		"revision":      summary.Revision,
		"treeDigest":    summary.TreeDigest,
		"manifestPath":  "go.mod",
		"ecosystem":     "go",
		"collector":     map[string]any{"name": "go", "version": "go1.27.5"},
		"command":       map[string]any{"label": "go list -m -json all && go mod graph"},
		"configuration": map[string]any{"moduleSource": "proxy.golang.org", "publicRegistry": true},
		"go": map[string]any{
			"modules": []map[string]any{
				{"path": "example.com/demo", "main": true},
				{"path": "github.com/google/uuid", "version": "v1.6.0", "indirect": true},
			},
			"graph": []string{
				"example.com/demo github.com/google/uuid@v1.6.0",
				"example.com/demo go@1.24",
				"go@1.24 toolchain@go1.24",
			},
		},
	}
	rawEvidence, err := json.Marshal(evidenceBody)
	if err != nil {
		t.Fatal(err)
	}
	// Invalid evidence publishes nothing.
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/"+projectID+"/dependencies/evidence", `{"revision":0}`, headers); r.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 invalid evidence, got %d %s", r.StatusCode, readBody(r))
	}
	expectNoEvent()
	evidenceRes := e.apiCall(http.MethodPost, "/api/v1/projects/"+projectID+"/dependencies/evidence", string(rawEvidence), headers)
	if evidenceRes.StatusCode != http.StatusCreated {
		t.Fatalf("submit evidence: %d %s", evidenceRes.StatusCode, readBody(evidenceRes))
	}
	nextResourceEvent()
	if got := queryCount.Load(); got != 0 {
		t.Fatalf("evidence sync must not call OSV, got %d", got)
	}
	expectNoEvent()

	previewRes := e.apiCall(http.MethodGet, "/api/v1/projects/"+projectID+"/dependencies/audit-preview?revision=2", "", nil)
	if previewRes.StatusCode != http.StatusOK {
		t.Fatalf("preview: %d %s", previewRes.StatusCode, readBody(previewRes))
	}
	var preview struct {
		Revision    int64  `json:"revision"`
		RootID      string `json:"rootId"`
		Scope       string `json:"scope"`
		ScopeDigest string `json:"scopeDigest"`
		Eligible    int    `json:"eligible"`
	}
	if err := json.Unmarshal([]byte(readBody(previewRes)), &preview); err != nil {
		t.Fatal(err)
	}
	if preview.Eligible != 1 || preview.ScopeDigest == "" {
		t.Fatalf("unexpected preview: %+v", preview)
	}
	consentBody, err := json.Marshal(map[string]any{
		"revision": preview.Revision, "rootId": preview.RootID, "scope": preview.Scope,
		"eligibleCount": preview.Eligible, "scopeDigest": preview.ScopeDigest,
	})
	if err != nil {
		t.Fatal(err)
	}
	consentRes := e.apiCall(http.MethodPost, "/api/v1/projects/"+projectID+"/dependencies/audit-consents", string(consentBody), headers)
	if consentRes.StatusCode != http.StatusCreated {
		t.Fatalf("consent: %d %s", consentRes.StatusCode, readBody(consentRes))
	}
	var consent struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(readBody(consentRes)), &consent); err != nil || consent.ID == "" {
		t.Fatalf("decode consent: %v %+v", err, consent)
	}
	expectNoEvent()

	startBody, err := json.Marshal(map[string]any{
		"consentId": consent.ID, "revision": preview.Revision, "rootId": preview.RootID, "confirm": true,
	})
	if err != nil {
		t.Fatal(err)
	}
	startRes := e.apiCall(http.MethodPost, "/api/v1/projects/"+projectID+"/dependencies/audits", string(startBody), headers)
	if startRes.StatusCode != http.StatusAccepted {
		t.Fatalf("start audit: %d %s", startRes.StatusCode, readBody(startRes))
	}
	var started struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(readBody(startRes)), &started); err != nil || started.ID == "" {
		t.Fatalf("decode started audit: %v %+v", err, started)
	}
	nextResourceEvent()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		res := e.apiCall(http.MethodGet, "/api/v1/projects/"+projectID+"/dependencies/audits/"+started.ID, "", nil)
		if res.StatusCode != http.StatusOK {
			t.Fatalf("get audit: %d %s", res.StatusCode, readBody(res))
		}
		var rec struct {
			Status string `json:"status"`
		}
		if err := json.Unmarshal([]byte(readBody(res)), &rec); err != nil {
			t.Fatal(err)
		}
		if rec.Status != "scanning" {
			if rec.Status != "completed" {
				t.Fatalf("expected completed audit, got %q", rec.Status)
			}
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	nextResourceEvent()
	if got := queryCount.Load(); got != 1 {
		t.Fatalf("expected exactly one OSV query for explicit scan, got %d", got)
	}
	expectNoEvent()
}
