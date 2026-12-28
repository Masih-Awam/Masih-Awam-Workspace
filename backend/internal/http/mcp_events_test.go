package httpapi_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestProjectOCCETagAndIfMatch(t *testing.T) {
	e, _ := newSandboxEnv(t)
	e.signedIn()

	body := sampleProjectJSON("occ-proj", "OCC App", "frontend", "react", "", "")
	created := e.apiCall("POST", "/api/v1/projects", body, map[string]string{"Origin": issuer})
	if created.StatusCode != 201 {
		t.Fatalf("create failed: %d %s", created.StatusCode, readBody(created))
	}
	if etag := created.Header.Get("ETag"); etag != `"v1"` {
		t.Fatalf("expected ETag \"v1\", got %q", etag)
	}

	// Bad If-Match header -> 400
	bad := e.apiCall("PUT", "/api/v1/projects/occ-proj", body, map[string]string{"Origin": issuer, "If-Match": `"bogus"`})
	if bad.StatusCode != 400 {
		t.Fatalf("expected 400 for invalid If-Match, got %d", bad.StatusCode)
	}

	// Stale If-Match -> 409 Conflict with RFC 9457 Problem Details extensions
	stale := e.apiCall("PUT", "/api/v1/projects/occ-proj", body, map[string]string{"Origin": issuer, "If-Match": `"v99"`})
	staleBody := readBody(stale)
	if stale.StatusCode != 409 {
		t.Fatalf("expected 409 for stale If-Match, got %d %s", stale.StatusCode, staleBody)
	}
	if ct := stale.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/problem+json") {
		t.Fatalf("expected application/problem+json Content-Type, got %q", ct)
	}
	var problem map[string]any
	if err := json.Unmarshal([]byte(staleBody), &problem); err != nil {
		t.Fatalf("invalid problem JSON: %v (%s)", err, staleBody)
	}
	if problem["code"] != "version_conflict" {
		t.Fatalf("expected code version_conflict, got %v", problem["code"])
	}
	if problem["currentVersion"] != float64(1) || problem["expectedVersion"] != float64(99) {
		t.Fatalf("expected currentVersion=1 and expectedVersion=99, got %#v", problem)
	}

	// Matching If-Match -> 200 and ETag advances to "v2"
	ok := e.apiCall("PUT", "/api/v1/projects/occ-proj", body, map[string]string{"Origin": issuer, "If-Match": `"v1"`})
	if ok.StatusCode != 200 {
		t.Fatalf("expected 200 for matching If-Match, got %d %s", ok.StatusCode, readBody(ok))
	}
	if etag := ok.Header.Get("ETag"); etag != `"v2"` {
		t.Fatalf("expected ETag \"v2\", got %q", etag)
	}
}

func TestMCPEndpointAuthAndTools(t *testing.T) {
	e, _ := newSandboxEnv(t)

	initPayload, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params": map[string]any{
			"protocolVersion": "2025-03-26",
			"capabilities":    map[string]any{},
			"clientInfo":      map[string]any{"name": "http-test", "version": "1.0.0"},
		},
	})

	// Unauthenticated -> 401
	unauth := e.apiCall("POST", "/mcp", string(initPayload), map[string]string{"Accept": "application/json, text/event-stream"})
	if unauth.StatusCode != 401 {
		t.Fatalf("expected 401 without auth, got %d", unauth.StatusCode)
	}

	// Invalid Bearer -> 401
	badBearer := e.apiCall("POST", "/mcp", string(initPayload), map[string]string{
		"Authorization": "Bearer invalid-token",
		"Accept":        "application/json, text/event-stream",
	})
	if badBearer.StatusCode != 401 {
		t.Fatalf("expected 401 with invalid bearer, got %d", badBearer.StatusCode)
	}

	// Authenticated via session cookie -> 200 initialize + project_list tool call
	e.signedIn()
	initResp := e.apiCall("POST", "/mcp", string(initPayload), map[string]string{"Accept": "application/json, text/event-stream"})
	if initResp.StatusCode != 200 {
		t.Fatalf("expected 200 on /mcp initialize, got %d %s", initResp.StatusCode, readBody(initResp))
	}

	callPayload, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      "project_list",
			"arguments": map[string]any{},
		},
	})
	callResp := e.apiCall("POST", "/mcp", string(callPayload), map[string]string{"Accept": "application/json, text/event-stream"})
	if callResp.StatusCode != 200 || !strings.Contains(readBody(callResp), "projects") {
		t.Fatalf("expected 200 with projects list, got %d %s", callResp.StatusCode, readBody(callResp))
	}
}

func TestProjectEventsSSEAuthValidationAndLiveDelivery(t *testing.T) {
	e, _ := newSandboxEnv(t)

	// Unauthenticated -> 401
	if r := e.apiCall("GET", "/api/v1/projects/p1/events", "", nil); r.StatusCode != 401 {
		t.Fatalf("expected 401 unauthenticated, got %d", r.StatusCode)
	}

	e.signedIn()
	if r := e.apiCall("GET", "/api/v1/projects/-bad/events", "", nil); r.StatusCode != 400 {
		t.Fatalf("expected 400 invalid id, got %d", r.StatusCode)
	}
	if r := e.apiCall("GET", "/api/v1/projects/missing/events", "", nil); r.StatusCode != 404 {
		t.Fatalf("expected 404 missing project, got %d", r.StatusCode)
	}

	// Create project, then listen on a real TCP port to verify live SSE streaming.
	body := sampleProjectJSON("sse-proj", "SSE App", "frontend", "react", "", "")
	if r := e.apiCall("POST", "/api/v1/projects", body, map[string]string{"Origin": issuer}); r.StatusCode != 201 {
		t.Fatalf("create failed: %d", r.StatusCode)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen failed: %v", err)
	}
	go func() { _ = e.app.Listener(ln) }()
	t.Cleanup(func() { _ = e.app.ShutdownWithTimeout(200 * time.Millisecond) })

	req, _ := http.NewRequest(http.MethodGet, "http://"+ln.Addr().String()+"/api/v1/projects/sse-proj/events", nil)
	for k, v := range e.jar {
		req.AddCookie(&http.Cookie{Name: k, Value: v})
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("SSE connect failed: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != 200 || !strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("unexpected SSE response: %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}

	reader := bufio.NewReader(resp.Body)
	connected := readSSEEventFrame(t, reader)
	if connected.event != "connected" {
		t.Fatalf("expected connected event, got %q", connected.event)
	}
	if connected.id == "" || !strings.Contains(connected.id, ":") {
		t.Fatalf("expected connected frame id cursor, got %q", connected.id)
	}
	var connectedPayload map[string]any
	if err := json.Unmarshal([]byte(connected.data), &connectedPayload); err != nil {
		t.Fatalf("invalid connected payload: %v", err)
	}
	for _, field := range []string{"cursor", "epoch", "revision"} {
		if _, ok := connectedPayload[field]; !ok {
			t.Fatalf("connected payload missing %q: %s", field, connected.data)
		}
	}

	// Trigger a project update and verify SSE delivers project.updated
	updReq, _ := http.NewRequest(http.MethodPut, "http://"+ln.Addr().String()+"/api/v1/projects/sse-proj", bytes.NewBufferString(body))
	updReq.Header.Set("Content-Type", "application/json")
	updReq.Header.Set("Origin", issuer)
	for k, v := range e.jar {
		updReq.AddCookie(&http.Cookie{Name: k, Value: v})
	}
	updResp, err := client.Do(updReq)
	if err != nil || updResp.StatusCode != 200 {
		t.Fatalf("PUT failed: err=%v resp=%+v", err, updResp)
	}
	_ = updResp.Body.Close()

	evt := readSSEEventFrame(t, reader)
	if evt.event != "project.updated" {
		t.Fatalf("expected project.updated event, got %q", evt.event)
	}
	if evt.id == "" || !strings.Contains(evt.id, ":") {
		t.Fatalf("expected project.updated frame id cursor, got %q", evt.id)
	}
}

type sseEventFrame struct {
	id    string
	event string
	data  string
}

func readSSEEventFrame(t *testing.T, reader *bufio.Reader) sseEventFrame {
	t.Helper()
	var frame sseEventFrame
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("read SSE frame: %v", err)
		}
		trimmed := strings.TrimRight(line, "\r\n")
		if trimmed == "" {
			if frame.event != "" {
				return frame
			}
			continue
		}
		switch {
		case strings.HasPrefix(trimmed, "id:"):
			frame.id = strings.TrimSpace(strings.TrimPrefix(trimmed, "id:"))
		case strings.HasPrefix(trimmed, "event:"):
			frame.event = strings.TrimSpace(strings.TrimPrefix(trimmed, "event:"))
		case strings.HasPrefix(trimmed, "data:"):
			frame.data = strings.TrimPrefix(strings.TrimPrefix(trimmed, "data:"), " ")
		}
	}
}
