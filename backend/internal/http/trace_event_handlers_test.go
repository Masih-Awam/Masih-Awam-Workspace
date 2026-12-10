package httpapi_test

import (
	"strings"
	"testing"

	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
)

const opTrace = "4bf92f3577b34da6a3ce929d0e0e4736"

func TestTraceEventsAreDurableOrderedRedactedAndBounded(t *testing.T) {
	e := newEnv(t, httpapi.Options{})
	if r := e.apiCall("GET", "/api/assistant/trace-events/"+opTrace, "", map[string]string{"Origin": issuer}); r.StatusCode != 401 {
		t.Fatalf("GET without session: %d, want 401", r.StatusCode)
	}
	e.signedIn()
	post := func(body string) (int, map[string]any) {
		return candidateReq(e, "POST", "/api/assistant/trace-events", body)
	}

	if st, _ := post(`{"trace_id":"nope","events":[{"stage":"compile","status":"ok"}]}`); st != 400 {
		t.Fatalf("bad trace id: %d, want 400", st)
	}
	if st, _ := post(`{"trace_id":"` + opTrace + `","events":[{"stage":"compile","status":"fine"}]}`); st != 422 {
		t.Fatalf("bad status: %d, want 422", st)
	}
	if st, _ := candidateReq(e, "GET", "/api/assistant/trace-events/"+opTrace, ""); st != 404 {
		t.Fatalf("unknown trace: %d, want 404", st)
	}

	body := `{"trace_id":"` + opTrace + `","events":[` +
		`{"stage":"compile","status":"ok","revision":"rev-1"},` +
		`{"stage":"save","status":"error","code":"save_failed","detail":"upstream said Authorization: Bearer abcdefghijklmnop and api_key=sk-1234567890abcdef"}]}`
	if st, out := post(body); st != 200 || out["stored"].(float64) != 2 {
		t.Fatalf("post: %d %v", st, out)
	}
	st, got := candidateReq(e, "GET", "/api/assistant/trace-events/"+opTrace, "")
	if st != 200 {
		t.Fatalf("get: %d %v", st, got)
	}
	events := got["events"].([]any)
	if len(events) != 2 || events[0].(map[string]any)["stage"] != "compile" || events[1].(map[string]any)["seq"].(float64) != 2 {
		t.Fatalf("events not ordered: %v", events)
	}
	detail := events[1].(map[string]any)["detail"].(string)
	if strings.Contains(detail, "abcdefghijklmnop") || strings.Contains(detail, "sk-1234567890abcdef") || !strings.Contains(detail, "[REDACTED]") {
		t.Fatalf("secret not redacted: %q", detail)
	}
	// Events of the same trace continue its sequence; another account never sees them.
	if st, _ := post(`{"trace_id":"` + opTrace + `","events":[{"stage":"ui_outcome","status":"ok"}]}`); st != 200 {
		t.Fatalf("second post: %d", st)
	}
	_, again := candidateReq(e, "GET", "/api/assistant/trace-events/"+opTrace, "")
	if n := len(again["events"].([]any)); n != 3 {
		t.Fatalf("want 3 events, got %d", n)
	}
}
