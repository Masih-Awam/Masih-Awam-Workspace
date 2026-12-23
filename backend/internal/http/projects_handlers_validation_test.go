package httpapi_test

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSaveProjectHardStructuralValidationAndDraftAllowance(t *testing.T) {
	e, _ := newSandboxEnv(t)
	e.signedIn()

	badCreate := sampleProjectJSON("proj-bad-create", "Invalid Creation", "frontend", "react", "", `,"elements":[{"id":"dup","kind":"screen","name":"One"},{"id":"dup","kind":"screen","name":"Two"}]`)
	createResp := e.apiCall("POST", "/api/v1/projects", badCreate, map[string]string{"Origin": issuer})
	createBody := readBody(createResp)
	if createResp.StatusCode != 422 || !strings.Contains(createBody, "duplicate_element_id") {
		t.Fatalf("invalid structural POST: status = %d, want 422 with duplicate_element_id, body = %s", createResp.StatusCode, createBody)
	}
	if missing := e.apiCall("GET", "/api/v1/projects/proj-bad-create", "", nil); missing.StatusCode != 404 {
		t.Fatalf("invalid project was persisted: GET status = %d, want 404", missing.StatusCode)
	}

	initial := sampleProjectJSON("proj-val", "Initial Portal", "frontend", "react", "", "")
	created := e.apiCall("POST", "/api/v1/projects", initial, map[string]string{"Origin": issuer})
	if created.StatusCode != 201 {
		t.Fatalf("create project: %d %s", created.StatusCode, readBody(created))
	}
	if got := created.Header.Get("ETag"); got != `"v1"` {
		t.Fatalf("initial ETag = %q, want %q", got, `"v1"`)
	}

	// Hard structural violation: duplicate element id (severity "error").
	badElements := `,"elements":[{"id":"el-1","kind":"screen","name":"Home"},{"id":"el-1","kind":"screen","name":"About"}]`
	badBody := sampleProjectJSON("proj-val", "Should Not Persist", "frontend", "react", "", badElements)
	resp := e.apiCall("PUT", "/api/v1/projects/proj-val", badBody, map[string]string{
		"Origin":   issuer,
		"If-Match": `"v1"`,
	})
	if resp.StatusCode != 422 {
		t.Fatalf("invalid structural PUT: status = %d, want 422, body = %s", resp.StatusCode, readBody(resp))
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/problem+json; charset=utf-8" {
		t.Errorf("Content-Type = %q, want %q", ct, "application/problem+json; charset=utf-8")
	}

	var problem struct {
		Type      string `json:"type"`
		Title     string `json:"title"`
		Status    int    `json:"status"`
		Detail    string `json:"detail"`
		Instance  string `json:"instance"`
		Code      string `json:"code"`
		Error     string `json:"error"`
		TraceID   string `json:"traceId"`
		RequestID string `json:"requestId"`
		Timestamp string `json:"timestamp"`
		Errors    []struct {
			Pointer string `json:"pointer"`
			Detail  string `json:"detail"`
			Code    string `json:"code"`
		} `json:"errors"`
	}
	if err := json.Unmarshal([]byte(readBody(resp)), &problem); err != nil {
		t.Fatalf("unmarshal problem details: %v", err)
	}
	if problem.Status != 422 || problem.Code != "validation_error" || problem.Error != "validation_error" {
		t.Fatalf("unexpected problem metadata: %+v", problem)
	}
	if problem.Type == "" || problem.Title == "" || problem.Detail == "" || problem.Instance == "" || problem.Timestamp == "" {
		t.Fatalf("missing required RFC 9457 fields: %+v", problem)
	}
	foundDup := false
	for _, item := range problem.Errors {
		if item.Code == "duplicate_element_id" && item.Pointer == "/elements/1/id" && item.Detail != "" {
			foundDup = true
			break
		}
	}
	if !foundDup {
		t.Fatalf("expected duplicate_element_id at /elements/1/id in errors, got %+v", problem.Errors)
	}

	// Verify stored project and revision were NOT modified.
	afterBad := e.apiCall("GET", "/api/v1/projects/proj-val", "", nil)
	if afterBad.StatusCode != 200 {
		t.Fatalf("get after rejected PUT: %d %s", afterBad.StatusCode, readBody(afterBad))
	}
	if got := afterBad.Header.Get("ETag"); got != `"v1"` {
		t.Fatalf("ETag after rejected PUT = %q, want %q", got, `"v1"`)
	}
	if raw := readBody(afterBad); !strings.Contains(raw, `"Initial Portal"`) || strings.Contains(raw, `"Should Not Persist"`) {
		t.Fatalf("stored project was modified after rejected PUT: %s", raw)
	}

	// Incomplete draft (warnings such as dangling_folder_ref / missing style preset) MUST still save cleanly with 200 OK.
	draftElements := `,"elements":[{"id":"el-1","kind":"screen","name":"Home","folderId":"missing-folder"}]`
	draftBody := sampleProjectJSON("proj-val", "Draft Portal", "frontend", "react", "", draftElements)
	draftResp := e.apiCall("PUT", "/api/v1/projects/proj-val", draftBody, map[string]string{
		"Origin":   issuer,
		"If-Match": `"v1"`,
	})
	if draftResp.StatusCode != 200 {
		t.Fatalf("incomplete draft PUT: status = %d, want 200, body = %s", draftResp.StatusCode, readBody(draftResp))
	}
	if got := draftResp.Header.Get("ETag"); got != `"v2"` {
		t.Fatalf("ETag after draft save = %q, want %q", got, `"v2"`)
	}
	if raw := readBody(draftResp); !strings.Contains(raw, `"Draft Portal"`) {
		t.Fatalf("expected updated draft name, got %s", raw)
	}
}

func TestProjectFlowGraphValidationAppliesToCreateAndSave(t *testing.T) {
	e, _ := newSandboxEnv(t)
	e.signedIn()
	badElements := `,"elements":[{"id":"flow-1","kind":"serverAction","name":"Switch action","nodes":[{"id":"start","type":"start","name":"Start","props":{}},{"id":"switch","type":"switch","name":"Switch","props":{"cases":"[{\"id\":\"active\",\"condition\":\"Active\"}]"}},{"id":"end","type":"end","name":"End","props":{}}],"edges":[{"id":"e-start","from":"start","to":"switch"},{"id":"e-switch","from":"switch","port":"case:missing","to":"end"}]}]`
	createdInvalid := e.apiCall("POST", "/api/v1/projects", sampleProjectJSON("bad-flow-create", "Bad flow", "backend", "nodejs", "express", badElements), map[string]string{"Origin": issuer})
	createBody := readBody(createdInvalid)
	if createdInvalid.StatusCode != 422 || !strings.Contains(createBody, "invalid_edge_port") || !strings.Contains(createBody, "/elements/0/edges/1/port") {
		t.Fatalf("invalid graph POST: status = %d, expected targeted 422, body = %s", createdInvalid.StatusCode, createBody)
	}

	initial := e.apiCall("POST", "/api/v1/projects", sampleProjectJSON("flow-save", "Initial", "backend", "nodejs", "express", ""), map[string]string{"Origin": issuer})
	if initial.StatusCode != 201 {
		t.Fatalf("create initial project: %d %s", initial.StatusCode, readBody(initial))
	}
	updatedInvalid := e.apiCall("PUT", "/api/v1/projects/flow-save", sampleProjectJSON("flow-save", "Should Not Save", "backend", "nodejs", "express", badElements), map[string]string{
		"Origin": issuer, "If-Match": `"v1"`,
	})
	updateBody := readBody(updatedInvalid)
	if updatedInvalid.StatusCode != 422 || !strings.Contains(updateBody, "invalid_edge_port") || !strings.Contains(updateBody, "/elements/0/edges/1/port") {
		t.Fatalf("invalid graph PUT: status = %d, expected targeted 422, body = %s", updatedInvalid.StatusCode, updateBody)
	}
	after := e.apiCall("GET", "/api/v1/projects/flow-save", "", nil)
	if after.StatusCode != 200 || after.Header.Get("ETag") != `"v1"` || !strings.Contains(readBody(after), `"Initial"`) {
		t.Fatalf("invalid graph save changed project: status=%d etag=%q body=%s", after.StatusCode, after.Header.Get("ETag"), readBody(after))
	}
}
