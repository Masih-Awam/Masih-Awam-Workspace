package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/nexus"
)

func TestAITracePropagationAndFixModeStripping(t *testing.T) {
	f := newFakeNexus(t)
	client := nexus.New(nexus.Config{
		PublicURL:    f.srv.URL,
		ClientID:     "workspace",
		ClientSecret: nexusSecret,
		RedirectURI:  issuer + "/api/v1/ai/callback",
	})
	e := newEnv(t, httpapi.Options{Nexus: client, NexusSecret: nexusSecret})
	e.signedIn()
	if r := connect(t, e, f, "/projects/proj-trace"); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("connect failed: %d", r.StatusCode)
	}
	if err := e.repo.CreateProject(context.Background(), &domain.Project{
		ID:      "proj-trace",
		Name:    "StockOpname",
		Kind:    "frontend",
		StackID: "react",
		Data:    `{"elements":[{"id":"sc-1","kind":"screen","name":"Home","route":"/","widgets":[]}]}`,
	}); err != nil {
		t.Fatalf("create project: %v", err)
	}

	const incomingTP = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	const incomingReqID = "req-trace-123"
	r := e.apiCall("POST", "/api/v1/ai/messages",
		`{"action":"fix_validation","validation_issues":["Missing CreateSession"],"mode":"planner","project_id":"proj-trace","conversation_id":"11111111-1111-4111-8111-111111111111"}`,
		map[string]string{
			"Origin":       issuer,
			"traceparent":  incomingTP,
			"X-Request-Id": incomingReqID,
		},
	)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", r.StatusCode)
	}
	if gotTP := r.Header.Get("traceparent"); !strings.HasPrefix(gotTP, "00-4bf92f3577b34da6a3ce929d0e0e4736-") {
		t.Fatalf("expected response traceparent preserving traceId, got %q", gotTP)
	}
	if gotReq := r.Header.Get("X-Request-Id"); gotReq != incomingReqID {
		t.Fatalf("expected X-Request-Id %q, got %q", incomingReqID, gotReq)
	}
	f.mu.Lock()
	lastCall := f.lastChat
	outbound := f.lastChatHeader
	f.mu.Unlock()
	if lastCall == nil {
		t.Fatalf("expected a nexus chat call")
	}
	if _, hasMode := lastCall["mode"]; hasMode {
		t.Fatalf("expected fix_validation to strip mode=planner, got %v", lastCall["mode"])
	}
	// The same trace is propagated to the execution service with a new span, and the request id is forwarded.
	outTP := outbound.Get("traceparent")
	if !strings.HasPrefix(outTP, "00-4bf92f3577b34da6a3ce929d0e0e4736-") {
		t.Fatalf("outbound traceparent must keep the trace id, got %q", outTP)
	}
	if strings.Contains(outTP, "-00f067aa0ba902b7-") {
		t.Fatalf("outbound traceparent must use a new span id, got %q", outTP)
	}
	if got := outbound.Get("X-Request-Id"); got != incomingReqID {
		t.Fatalf("outbound X-Request-Id = %q, want %q", got, incomingReqID)
	}
}

func TestRelayedStreamWithoutTerminalEventEndsWithTypedErrorAndTraceID(t *testing.T) {
	f := newFakeNexus(t)
	client := nexus.New(nexus.Config{
		PublicURL:    f.srv.URL,
		ClientID:     "workspace",
		ClientSecret: nexusSecret,
		RedirectURI:  issuer + "/api/v1/ai/callback",
	})
	e := newEnv(t, httpapi.Options{Nexus: client, NexusSecret: nexusSecret})
	e.signedIn()
	if r := connect(t, e, f, "/"); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("connect failed: %d", r.StatusCode)
	}
	const tp = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	send := func() string {
		r := e.apiCall("POST", "/api/v1/ai/messages", `{"content":"build","conversation_id":"11111111-1111-4111-8111-111111111111"}`,
			map[string]string{"Origin": issuer, "traceparent": tp})
		return readBody(r)
	}

	// A complete stream is relayed untouched: no synthesized error.
	if body := send(); strings.Contains(body, "upstream_stream_interrupted") || !strings.Contains(body, `"type":"done"`) {
		t.Fatalf("a complete stream must be relayed as is: %q", body)
	}

	// A stream that ends without done/error is not success: the client gets a typed terminal error with the trace id.
	f.mu.Lock()
	f.truncate = true
	f.mu.Unlock()
	body := send()
	if !strings.Contains(body, `"code":"upstream_stream_interrupted"`) || !strings.Contains(body, `"traceId":"4bf92f3577b34da6a3ce929d0e0e4736"`) {
		t.Fatalf("expected a typed terminal error carrying the trace id, got %q", body)
	}
	if strings.Contains(body, `"type":"done"`) {
		t.Fatalf("an interrupted stream must never look completed: %q", body)
	}
}

func TestDeliveredDocumentIsRelayedWholeToTheClient(t *testing.T) {
	f := newFakeNexus(t)
	client := nexus.New(nexus.Config{
		PublicURL:    f.srv.URL,
		ClientID:     "workspace",
		ClientSecret: nexusSecret,
		RedirectURI:  issuer + "/api/v1/ai/callback",
	})
	e := newEnv(t, httpapi.Options{Nexus: client, NexusSecret: nexusSecret})
	e.signedIn()
	if r := connect(t, e, f, "/"); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("connect failed: %d", r.StatusCode)
	}
	// A research file is far bigger than one read of the relay's buffer, with line breaks and quotes in it.
	text := "# Research: Shop\n\n" + strings.Repeat("1. A \"finding\" with some words. [1]\n", 6000)
	f.mu.Lock()
	f.documentText = text
	f.mu.Unlock()
	r := e.apiCall("POST", "/api/v1/ai/messages", `{"content":"build","conversation_id":"11111111-1111-4111-8111-111111111111"}`, map[string]string{"Origin": issuer})
	body := readBody(r)
	if len(text) < 100_000 {
		t.Fatalf("the test document must be large: %d", len(text))
	}

	// Every event in the relayed stream parses, and the document arrives whole and in order.
	var types []string
	var delivered string
	for _, block := range strings.Split(body, "\n\n") {
		line := strings.TrimPrefix(strings.TrimSpace(block), "data: ")
		if line == "" {
			continue
		}
		var ev struct {
			Type, Name, MimeType, Content string
		}
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			t.Fatalf("a relayed event does not parse (%v): %.80q", err, line)
		}
		types = append(types, ev.Type)
		if ev.Type == "document" {
			delivered = ev.Content
			if ev.Name != "research.md" || ev.MimeType != "text/markdown" {
				t.Fatalf("document metadata: %+v", ev)
			}
		}
	}
	if strings.Join(types, ",") != "start,document,delta,delta,done" {
		t.Fatalf("event order: %v", types)
	}
	if delivered != strings.NewReplacer(`\n`, "\n", `\"`, `"`).Replace(text) {
		t.Fatalf("the document was altered on the way: %d bytes vs %d", len(delivered), len(text))
	}
}

func TestSnapshotCatalogReportsSavedAndRetainedSymbols(t *testing.T) {
	f := newFakeNexus(t)
	client := nexus.New(nexus.Config{
		PublicURL:    f.srv.URL,
		ClientID:     "workspace",
		ClientSecret: nexusSecret,
		RedirectURI:  issuer + "/api/v1/ai/callback",
	})
	e := newEnv(t, httpapi.Options{Nexus: client, NexusSecret: nexusSecret})
	e.signedIn()
	if r := connect(t, e, f, "/projects/proj-sym"); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("connect failed: %d", r.StatusCode)
	}
	if err := e.repo.CreateProject(context.Background(), &domain.Project{
		ID: "proj-sym", Name: "Stock", Kind: "frontend", StackID: "react",
		Data: `{"elements":[{"id":"v1","kind":"clientVariable","name":"Items"},{"id":"s1","kind":"sessionVariable","name":"Role"},{"id":"sc1","kind":"screen","name":"Home","route":"/","widgets":[]}]}`,
	}); err != nil {
		t.Fatalf("create project: %v", err)
	}
	catalog := func() map[string]any {
		r := e.apiCall("POST", "/api/v1/ai/messages",
			`{"action":"fix_validation","validation_issues":["x"],"project_id":"proj-sym","conversation_id":"11111111-1111-4111-8111-111111111111"}`,
			map[string]string{"Origin": issuer})
		readBody(r)
		f.mu.Lock()
		defer f.mu.Unlock()
		snap, _ := f.lastChat["snapshot"].(map[string]any)
		cat, _ := snap["catalog"].(map[string]any)
		return cat
	}
	strs := func(v any) []string {
		var out []string
		for _, x := range v.([]any) {
			out = append(out, x.(string))
		}
		return out
	}

	cat := catalog()
	if got := strs(cat["existingVariables"]); len(got) != 2 || got[0] != "Items" || got[1] != "Role" {
		t.Fatalf("saved variables must be reported, got %v", got)
	}
	if _, has := cat["retainedVariables"]; has {
		t.Fatalf("no candidate is retained, so nothing may be reported as retained: %v", cat["retainedVariables"])
	}

	// A retained, current candidate: only its declared NAMES are attached, never its payload.
	_, revSym := candidateReq(e, "GET", "/api/v1/projects/proj-sym/revision", "")
	put := `{"expected_base_revision":"` + revSym["revision"].(string) + `","status":"rejected","payload":"{\"variables\":[{\"name\":\"SelectedSession\"}],\"actions\":[{\"name\":\"OpenSession\"}],\"blocks\":[{\"name\":\"TopBar\"}]}","diagnostics":["d"]}`
	if r := e.apiCall("PUT", "/api/v1/projects/proj-sym/assistant-candidate", put, map[string]string{"Origin": issuer}); r.StatusCode != 200 {
		t.Fatalf("retain candidate: %d", r.StatusCode)
	}
	cat = catalog()
	if got := strs(cat["retainedVariables"]); len(got) != 1 || got[0] != "SelectedSession" {
		t.Fatalf("retained variables: %v", got)
	}
	if got := strs(cat["retainedActions"]); len(got) != 1 || got[0] != "OpenSession" {
		t.Fatalf("retained actions: %v", got)
	}
	if got := strs(cat["retainedBlocks"]); len(got) != 1 || got[0] != "TopBar" {
		t.Fatalf("retained blocks: %v", got)
	}
	if got := strs(cat["existingVariables"]); len(got) != 2 {
		t.Fatalf("retained names must never leak into the saved list: %v", got)
	}
	// The diagnostics here are just "x": no element is named, so no definition is attached.
	if _, has := cat["retainedElements"]; has {
		t.Fatalf("no diagnostic names a retained element, so none may be attached: %v", cat["retainedElements"])
	}

	// The saved project changes: the candidate is stale, so nothing is attached.
	if err := e.repo.SaveProject(context.Background(), &domain.Project{
		ID: "proj-sym", Name: "Stock", Kind: "frontend", StackID: "react",
		Data: `{"elements":[{"id":"v1","kind":"clientVariable","name":"Items"}]}`,
	}); err != nil {
		t.Fatalf("save project: %v", err)
	}
	if _, has := catalog()["retainedVariables"]; has {
		t.Fatal("a stale candidate must not be attached")
	}
}

func TestRetainedElementDefinitionsAreScopedToTheDiagnostics(t *testing.T) {
	f := newFakeNexus(t)
	client := nexus.New(nexus.Config{PublicURL: f.srv.URL, ClientID: "workspace", ClientSecret: nexusSecret, RedirectURI: issuer + "/api/v1/ai/callback"})
	e := newEnv(t, httpapi.Options{Nexus: client, NexusSecret: nexusSecret})
	e.signedIn()
	if r := connect(t, e, f, "/projects/proj-el"); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("connect failed: %d", r.StatusCode)
	}
	if err := e.repo.CreateProject(context.Background(), &domain.Project{
		ID: "proj-el", Name: "Stock", Kind: "frontend", StackID: "react", Data: `{"elements":[]}`,
	}); err != nil {
		t.Fatal(err)
	}
	payload := `{"actions":[{"name":"OpenSession","steps":[{"navigate":{"screen":"CountDetail"}}]},{"name":"Unrelated","steps":[]}],"screens":[{"name":"CountDetail","route":"/counts/:id"},{"name":"Other","route":"/o"}]}`
	_, revEl := candidateReq(e, "GET", "/api/v1/projects/proj-el/revision", "")
	body, _ := json.Marshal(map[string]any{"status": "rejected", "expected_base_revision": revEl["revision"], "payload": payload, "diagnostics": []string{"d"}})
	if r := e.apiCall("PUT", "/api/v1/projects/proj-el/assistant-candidate", string(body), map[string]string{"Origin": issuer}); r.StatusCode != 200 {
		t.Fatalf("retain: %d", r.StatusCode)
	}
	msg := `{"action":"fix_validation","validation_issues":["action OpenSession step 2: navigate \"CountDetail\" has no input \"Id\"."],"project_id":"proj-el","conversation_id":"11111111-1111-4111-8111-111111111111"}`
	readBody(e.apiCall("POST", "/api/v1/ai/messages", msg, map[string]string{"Origin": issuer}))
	f.mu.Lock()
	defer f.mu.Unlock()
	snap, _ := f.lastChat["snapshot"].(map[string]any)
	cat, _ := snap["catalog"].(map[string]any)
	els, _ := cat["retainedElements"].([]any)
	joined := ""
	for _, x := range els {
		joined += x.(string) + "\n"
	}
	if len(els) != 2 || !strings.Contains(joined, "actions: {\"name\":\"OpenSession\"") || !strings.Contains(joined, "screens: {\"name\":\"CountDetail\"") {
		t.Fatalf("expected exactly the two named elements, got %v", els)
	}
	if strings.Contains(joined, "Unrelated") || strings.Contains(joined, "Other") {
		t.Fatalf("unnamed elements must not be attached: %v", els)
	}
}

func TestContinuationCheckpointIsForwardedUntouched(t *testing.T) {
	f := newFakeNexus(t)
	client := nexus.New(nexus.Config{PublicURL: f.srv.URL, ClientID: "workspace", ClientSecret: nexusSecret, RedirectURI: issuer + "/api/v1/ai/callback"})
	e := newEnv(t, httpapi.Options{Nexus: client, NexusSecret: nexusSecret})
	e.signedIn()
	if r := connect(t, e, f, "/projects/proj-cp"); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("connect failed: %d", r.StatusCode)
	}
	if err := e.repo.CreateProject(context.Background(), &domain.Project{ID: "proj-cp", Name: "P", Kind: "frontend", StackID: "react", Data: `{"elements":[]}`}); err != nil {
		t.Fatalf("create project: %v", err)
	}
	r := e.apiCall("POST", "/api/v1/ai/messages",
		`{"action":"approve_handoff","continuation_checkpoint":{"plan_id":"plan-1","completed_route_ids":["r1","r2"]},"project_id":"proj-cp","conversation_id":"11111111-1111-4111-8111-111111111111"}`,
		map[string]string{"Origin": issuer})
	if r.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", r.StatusCode)
	}
	f.mu.Lock()
	call := f.lastChat
	f.mu.Unlock()
	cp, ok := call["continuation_checkpoint"].(map[string]any)
	if !ok || cp["plan_id"] != "plan-1" {
		t.Fatalf("checkpoint not forwarded: %v", call["continuation_checkpoint"])
	}
	if ids, _ := cp["completed_route_ids"].([]any); len(ids) != 2 {
		t.Fatalf("route ids not forwarded: %v", cp["completed_route_ids"])
	}
}
