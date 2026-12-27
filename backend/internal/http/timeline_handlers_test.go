package httpapi_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/execbroker"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

func TestTimelineHTTPValidationOCCAndCustomPath(t *testing.T) {
	dir := t.TempDir()
	projStore, err := store.NewFileProjectStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	e := newEnv(t, httpapi.Options{Projects: projStore, ProjectsDir: dir})
	sameOrigin := map[string]string{"Origin": issuer}

	// Unauthenticated request fails closed.
	if r := e.apiCall(http.MethodGet, "/api/v1/projects/tl-http-test/ide/timeline", "", nil); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated GET, got %d", r.StatusCode)
	}

	e.signedIn()
	projPayload := `{"id":"tl-http-test","name":"Timeline HTTP Test","kind":"general","stackId":"media","authoringMode":"highcode","colorId":"blue","elements":[]}`
	if r := e.apiCall(http.MethodPost, "/api/v1/projects", projPayload, sameOrigin); r.StatusCode != http.StatusCreated {
		t.Fatalf("create project: %d body=%s", r.StatusCode, readBody(r))
	}

	// Seed custom timelinePath via changeset.
	csBody, _ := json.Marshal(map[string]any{
		"expectedRevision": 1,
		"message":          "declare custom timelinePath",
		"ops": []map[string]any{
			{
				"op":      "upsert",
				"path":    "mawam.workspace.json",
				"content": `{"schemaVersion":1,"workloadKind":"media","timelinePath":"captions/id.timeline.json"}`,
			},
		},
	})
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/tl-http-test/files/changeset", string(csBody), sameOrigin); r.StatusCode != http.StatusOK {
		t.Fatalf("changeset failed: %d body=%s", r.StatusCode, readBody(r))
	}

	// GET returns declared custom timelinePath.
	getResp := e.apiCall(http.MethodGet, "/api/v1/projects/tl-http-test/ide/timeline", "", nil)
	if getResp.StatusCode != http.StatusOK {
		t.Fatalf("GET timeline failed: %d body=%s", getResp.StatusCode, readBody(getResp))
	}
	var got struct {
		Revision     int64  `json:"revision"`
		TimelinePath string `json:"timelinePath"`
	}
	_ = json.NewDecoder(getResp.Body).Decode(&got)
	if got.TimelinePath != "captions/id.timeline.json" {
		t.Fatalf("expected custom timelinePath, got %q", got.TimelinePath)
	}

	// Overlapping cues must be rejected (422).
	badBody, _ := json.Marshal(map[string]any{
		"expectedRevision": got.Revision,
		"timeline": execbroker.MediaTimeline{
			SchemaVersion: 1,
			Language:      "id",
			Cues: []execbroker.TimelineCue{
				{ID: "c1", StartSec: 0, EndSec: 2, Text: "Satu"},
				{ID: "c2", StartSec: 1.5, EndSec: 3, Text: "Tumpang tindih"},
			},
		},
	})
	if r := e.apiCall(http.MethodPut, "/api/v1/projects/tl-http-test/ide/timeline", string(badBody), sameOrigin); r.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for overlapping cues, got %d body=%s", r.StatusCode, readBody(r))
	}

	// Valid PUT succeeds and saves to custom timelinePath.
	okBody, _ := json.Marshal(map[string]any{
		"expectedRevision": got.Revision,
		"timeline": execbroker.MediaTimeline{
			SchemaVersion: 1,
			Language:      "id",
			Cues: []execbroker.TimelineCue{
				{ID: "c1", StartSec: 0, EndSec: 2, Text: "Halo dari Studio"},
				{ID: "c2", StartSec: 2, EndSec: 4, Text: "Subtitel manual siap"},
			},
		},
	})
	if r := e.apiCall(http.MethodPut, "/api/v1/projects/tl-http-test/ide/timeline", string(okBody), sameOrigin); r.StatusCode != http.StatusOK {
		t.Fatalf("valid PUT failed: %d body=%s", r.StatusCode, readBody(r))
	}

	// Stale expectedRevision returns 409 Conflict.
	if r := e.apiCall(http.MethodPut, "/api/v1/projects/tl-http-test/ide/timeline", string(okBody), sameOrigin); r.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 for stale revision, got %d body=%s", r.StatusCode, readBody(r))
	}
}
