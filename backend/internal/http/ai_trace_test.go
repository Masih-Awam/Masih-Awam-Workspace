package httpapi_test

import (
	"context"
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
		RedirectURI:  issuer + "/api/ai/callback",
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
	r := e.apiCall("POST", "/api/ai/messages",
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
		RedirectURI:  issuer + "/api/ai/callback",
	})
	e := newEnv(t, httpapi.Options{Nexus: client, NexusSecret: nexusSecret})
	e.signedIn()
	if r := connect(t, e, f, "/"); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("connect failed: %d", r.StatusCode)
	}
	const tp = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	send := func() string {
		r := e.apiCall("POST", "/api/ai/messages", `{"content":"build","conversation_id":"11111111-1111-4111-8111-111111111111"}`,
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
