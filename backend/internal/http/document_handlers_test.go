package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
)

const documentProject = `{"id":"fe-docs","name":"Shop","description":"","kind":"frontend","stackId":"react","colorId":"green","updatedAt":1000,"elements":[]}`

func docCall(e *env, method, path, body string) (int, map[string]any, string) {
	e.t.Helper()
	hdr := map[string]string{"Origin": issuer}
	if method == "DELETE" || method == "PUT" {
		hdr["Content-Type"] = "application/json"
	}
	r := e.apiCall(method, path, body, hdr)
	raw := readBody(r)
	var out map[string]any
	_ = json.Unmarshal([]byte(raw), &out)
	return r.StatusCode, out, raw
}

func docBody(extra string) string {
	return `{"kind":"research","name":"research.md","mime_type":"text/markdown","content":"# Research: Shop\n\n1. A finding. [1]","conversation_id":"conv-1","message_id":"msg-1","project_id":"fe-docs"` + extra + `}`
}

func TestDocumentRoutesRequireSessionAndSameOrigin(t *testing.T) {
	e := newEnv(t, httpapi.Options{})
	for _, c := range []struct{ method, path string }{{"GET", "/api/v1/documents"}, {"PUT", "/api/v1/documents"}, {"GET", "/api/v1/documents/x"}, {"DELETE", "/api/v1/documents/x"}} {
		if r := e.apiCall(c.method, c.path, `{}`, map[string]string{"Origin": issuer, "Content-Type": "application/json"}); r.StatusCode != 401 {
			t.Errorf("%s %s without a session: %d, want 401", c.method, c.path, r.StatusCode)
		}
	}
	e.signedIn()
	if r := e.apiCall("PUT", "/api/v1/documents", docBody(""), map[string]string{"Origin": "https://evil.example", "Content-Type": "application/json"}); r.StatusCode != 403 {
		t.Errorf("PUT foreign Origin: %d, want 403", r.StatusCode)
	}
	if r := e.apiCall("DELETE", "/api/v1/documents/x", "", map[string]string{"Origin": "https://evil.example", "Content-Type": "application/json"}); r.StatusCode != 403 {
		t.Errorf("DELETE foreign Origin: %d, want 403", r.StatusCode)
	}
}

func TestDocumentIsSavedListedReadReplacedAndDeleted(t *testing.T) {
	e := newEnv(t, httpapi.Options{})
	e.signedIn()
	if st, body, _ := docCall(e, "POST", "/api/v1/projects", documentProject); st != 201 {
		t.Fatalf("create project: %d %v", st, body)
	}

	st, saved, _ := docCall(e, "PUT", "/api/v1/documents", docBody(`,"data":"{\"version\":2}"`))
	if st != 200 || saved["id"] == "" || saved["title"] != "Research: Shop" || saved["kind"] != "research" || saved["project_id"] != "fe-docs" {
		t.Fatalf("save: %d %v", st, saved)
	}
	id := saved["id"].(string)

	st, list, raw := docCall(e, "GET", "/api/v1/documents", "")
	var items []map[string]any
	_ = json.Unmarshal([]byte(raw), &items)
	if st != 200 || len(items) != 1 || items[0]["id"] != id {
		t.Fatalf("list: %d %v", st, list)
	}
	// A list carries no text.
	if _, has := items[0]["content"]; has || items[0]["size"].(float64) == 0 {
		t.Fatalf("a summary has a size but not the text: %v", items[0])
	}

	st, got, _ := docCall(e, "GET", "/api/v1/documents/"+id, "")
	if st != 200 || !strings.Contains(got["content"].(string), "A finding.") || got["data"] != `{"version":2}` {
		t.Fatalf("read: %d %v", st, got)
	}

	// The same message, kind and name again is the same document, replaced.
	st, again, _ := docCall(e, "PUT", "/api/v1/documents", strings.Replace(docBody(""), "A finding.", "A newer finding.", 1))
	if st != 200 || again["id"] != id || !strings.Contains(again["content"].(string), "newer") {
		t.Fatalf("replace: %d %v", st, again)
	}
	if _, _, raw := docCall(e, "GET", "/api/v1/documents", ""); strings.Count(raw, `"id"`) != 1 {
		t.Fatalf("still one document: %s", raw)
	}

	// A research in a later message of the same conversation is kept beside it: that is the history.
	later := strings.Replace(docBody(""), "msg-1", "msg-2", 1)
	if st, resp, _ := docCall(e, "PUT", "/api/v1/documents", later); st != 200 || resp["id"] == id || resp["message_id"] != "msg-2" {
		t.Fatalf("a later message keeps its own: %d %v", st, resp)
	}

	// Filters.
	for _, c := range []struct {
		query string
		want  int
	}{{"?project=fe-docs", 2}, {"?project=other", 0}, {"?kind=research", 2}, {"?kind=plan", 0}, {"?conversation=conv-1", 2}, {"?conversation=conv-9", 0}} {
		_, _, raw := docCall(e, "GET", "/api/v1/documents"+c.query, "")
		if n := strings.Count(raw, `"id"`); n != c.want {
			t.Errorf("list %s: %d documents, want %d (%s)", c.query, n, c.want, raw)
		}
	}
	if st, _, _ := docCall(e, "GET", "/api/v1/documents?kind=nonsense", ""); st != 400 {
		t.Errorf("bad kind filter: %d, want 400", st)
	}
	if st, _, _ := docCall(e, "GET", "/api/v1/documents?conversation=a%20b", ""); st != 400 {
		t.Errorf("bad conversation filter: %d, want 400", st)
	}

	if st, _, _ := docCall(e, "DELETE", "/api/v1/documents/"+id, ""); st != 204 {
		t.Fatalf("delete: %d, want 204", st)
	}
	if st, _, _ := docCall(e, "GET", "/api/v1/documents/"+id, ""); st != 404 {
		t.Fatalf("after delete: %d, want 404", st)
	}
	if st, _, _ := docCall(e, "DELETE", "/api/v1/documents/"+id, ""); st != 404 {
		t.Fatalf("delete twice: %d, want 404", st)
	}
}

func TestDocumentOfAnotherPersonIsNotVisibleOrDeletable(t *testing.T) {
	e := newEnv(t, httpapi.Options{})
	e.signedIn()
	// A document that belongs to someone else, written straight into the store.
	theirs, err := e.repo.SaveDocument(context.Background(), &domain.Document{
		ID: "theirs-1", AccountID: "someone-else", Kind: domain.DocumentResearch, Name: "research.md", Title: "Theirs", MimeType: "text/markdown", Content: "# Theirs",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, raw := docCall(e, "GET", "/api/v1/documents", ""); strings.Contains(raw, "theirs-1") || strings.Contains(raw, "Theirs") {
		t.Fatalf("their document is in my list: %s", raw)
	}
	if st, _, _ := docCall(e, "GET", "/api/v1/documents/"+theirs.ID, ""); st != 404 {
		t.Fatalf("read theirs: %d, want 404", st)
	}
	if st, _, _ := docCall(e, "DELETE", "/api/v1/documents/"+theirs.ID, ""); st != 404 {
		t.Fatalf("delete theirs: %d, want 404", st)
	}
	if still, err := e.repo.DocumentByID(context.Background(), "someone-else", theirs.ID); err != nil || still == nil {
		t.Fatalf("their document must survive: %v", err)
	}
}

func TestDocumentIsValidatedAndStoredAsInertText(t *testing.T) {
	e := newEnv(t, httpapi.Options{})
	e.signedIn()
	bad := []struct{ name, body, code string }{
		{"unknown kind", strings.Replace(docBody(""), `"kind":"research"`, `"kind":"video"`, 1), "invalid_kind"},
		{"name with a path", strings.Replace(docBody(""), `research.md`, `../research.md`, 1), "invalid_name"},
		{"not markdown", strings.Replace(docBody(""), `text/markdown`, `text/html`, 1), "invalid_mime_type"},
		{"empty content", strings.Replace(docBody(""), `# Research: Shop\n\n1. A finding. [1]`, `   `, 1), "invalid_content"},
		{"oversize content", strings.Replace(docBody(""), `1. A finding. [1]`, strings.Repeat("x", domain.MaxDocumentContentBytes+1), 1), "invalid_content"},
		{"data that is not JSON", docBody(`,"data":"not json"`), "invalid_data"},
		{"bad conversation", strings.Replace(docBody(""), `conv-1`, `conv 1; drop`, 1), "invalid_conversation"},
		{"bad message id", strings.Replace(docBody(""), `msg-1`, `msg 1; drop`, 1), "invalid_message"},
		{"bad project id", strings.Replace(docBody(""), `fe-docs`, `../etc`, 1), "invalid_project"},
		{"no such project", strings.Replace(docBody(""), `fe-docs`, `nothere`, 1), "unknown_project"},
	}
	for _, c := range bad {
		st, body, _ := docCall(e, "PUT", "/api/v1/documents", c.body)
		if st != 422 && st != 400 {
			t.Errorf("%s: %d, want 422", c.name, st)
		}
		if code, _ := body["code"].(string); code != "" && code != c.code {
			t.Errorf("%s: code %q, want %q", c.name, code, c.code)
		}
	}

	// Markup in the text is stored as text, byte for byte; it is the viewer's job never to render it as HTML.
	html := `# <script>alert(1)</script>\n\n<img src=x onerror=alert(1)> [x](javascript:alert(1))`
	st, saved, _ := docCall(e, "PUT", "/api/v1/documents", fmt.Sprintf(`{"kind":"research","name":"html.md","mime_type":"text/markdown","content":"%s"}`, html))
	if st != 200 {
		t.Fatalf("save: %d %v", st, saved)
	}
	st, got, _ := docCall(e, "GET", "/api/v1/documents/"+saved["id"].(string), "")
	if st != 200 || !strings.Contains(got["content"].(string), "<script>alert(1)</script>") {
		t.Fatalf("stored as text: %d %v", st, got)
	}
	if st, _, _ := docCall(e, "GET", "/api/v1/documents/"+saved["id"].(string), ""); st != 200 {
		t.Fatal("read twice")
	}
}

func TestTheLibraryIsFullAfterTwoHundredDocuments(t *testing.T) {
	e := newEnv(t, httpapi.Options{})
	e.signedIn()
	for i := 0; i < domain.MaxDocumentsPerAccount; i++ {
		body := fmt.Sprintf(`{"kind":"research","name":"research.md","mime_type":"text/markdown","content":"# R%d","conversation_id":"c%d"}`, i, i)
		if st, resp, _ := docCall(e, "PUT", "/api/v1/documents", body); st != 200 {
			t.Fatalf("save %d: %d %v", i, st, resp)
		}
	}
	st, resp, _ := docCall(e, "PUT", "/api/v1/documents", `{"kind":"research","name":"research.md","mime_type":"text/markdown","content":"# One more","conversation_id":"overflow"}`)
	if st != 409 || resp["code"] != "library_full" {
		t.Fatalf("over the limit: %d %v, want 409 library_full", st, resp)
	}
	// Replacing an existing one still works.
	if st, resp, _ := docCall(e, "PUT", "/api/v1/documents", `{"kind":"research","name":"research.md","mime_type":"text/markdown","content":"# R0 again","conversation_id":"c0"}`); st != 200 {
		t.Fatalf("replace when full: %d %v", st, resp)
	}
}

// A plan the assistant delivers is a document of its own kind, with its structured plan kept beside it.
func TestAPlanIsSavedAndListedAsAPlan(t *testing.T) {
	e := newEnv(t, httpapi.Options{})
	e.signedIn()
	if r := e.apiCall("POST", "/api/v1/projects", documentProject, map[string]string{"Origin": issuer}); r.StatusCode != 201 {
		t.Fatalf("create project: %d", r.StatusCode)
	}
	body := `{"kind":"plan","name":"plan.md","mime_type":"text/markdown","content":"# Implementation plan: Shop\n\n**Screen 1 of 1: Catalog**","data":"{\"version\":1,\"plan\":{\"screens\":[]}}","conversation_id":"conv-1","message_id":"msg-1","project_id":"fe-docs"}`
	st, saved, raw := docCall(e, "PUT", "/api/v1/documents", body)
	if st != 200 || saved["kind"] != "plan" || saved["title"] != "Implementation plan: Shop" || saved["name"] != "plan.md" {
		t.Fatalf("save a plan: %d %s", st, raw)
	}
	id, _ := saved["id"].(string)
	if st, list, raw := docCall(e, "GET", "/api/v1/documents?kind=plan", ""); st != 200 || !strings.Contains(raw, id) || strings.Contains(raw, "Screen 1 of 1") {
		t.Fatalf("list plans: %d %v %s", st, list, raw)
	}
	if st, _, raw := docCall(e, "GET", "/api/v1/documents?kind=research", ""); st != 200 || strings.Contains(raw, id) {
		t.Fatalf("a plan listed as research: %d %s", st, raw)
	}
	st, full, raw := docCall(e, "GET", "/api/v1/documents/"+id, "")
	if st != 200 || !strings.Contains(raw, "Screen 1 of 1: Catalog") || full["data"] == nil || !strings.Contains(raw, `\"version\":1`) {
		t.Fatalf("read a plan with its data: %d %s", st, raw)
	}
}
