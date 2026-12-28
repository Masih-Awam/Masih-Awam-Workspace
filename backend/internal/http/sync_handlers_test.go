package httpapi_test

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/execbroker"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func newSyncEnv(t *testing.T, bus *studio.EventBus, heartbeat, revalidate time.Duration) (*env, string, *store.FileProjectStore) {
	t.Helper()
	dir := t.TempDir()
	fs, err := store.NewFileProjectStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if bus == nil {
		bus = studio.NewEventBus()
	}
	e := newEnv(t, httpapi.Options{
		Projects:        fs,
		ProjectsDir:     dir,
		Events:          bus,
		EventHeartbeat:  heartbeat,
		EventRevalidate: revalidate,
	})
	return e, dir, fs
}

func startSSEServer(t *testing.T, e *env) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	go func() { _ = e.app.Listener(ln) }()
	t.Cleanup(func() { _ = e.app.ShutdownWithTimeout(200 * time.Millisecond) })
	return "http://" + ln.Addr().String()
}

func openSSEStream(t *testing.T, e *env, ctx context.Context, baseURL, path string, headers map[string]string) (*http.Response, *bufio.Reader) {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	for k, v := range e.jar {
		req.AddCookie(&http.Cookie{Name: k, Value: v})
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("SSE connect %s: %v", path, err)
	}
	if resp.StatusCode != http.StatusOK || !strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		t.Fatalf("unexpected SSE response %d %q %s", resp.StatusCode, resp.Header.Get("Content-Type"), body)
	}
	return resp, bufio.NewReader(resp.Body)
}

type syncSSEFrame struct {
	ID    string
	Event string
	Data  string
}

func readSyncSSEFrame(t *testing.T, reader *bufio.Reader) syncSSEFrame {
	t.Helper()
	var frame syncSSEFrame
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("read SSE frame: %v", err)
		}
		trimmed := strings.TrimRight(line, "\r\n")
		if trimmed == "" {
			if frame.Event != "" {
				return frame
			}
			continue
		}
		switch {
		case strings.HasPrefix(trimmed, "id:"):
			frame.ID = strings.TrimSpace(strings.TrimPrefix(trimmed, "id:"))
		case strings.HasPrefix(trimmed, "event:"):
			frame.Event = strings.TrimSpace(strings.TrimPrefix(trimmed, "event:"))
		case strings.HasPrefix(trimmed, "data:"):
			frame.Data = strings.TrimPrefix(strings.TrimPrefix(trimmed, "data:"), " ")
		case strings.HasPrefix(trimmed, ":"):
		}
	}
}

func decodeFramePayload(t *testing.T, frame syncSSEFrame) map[string]any {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal([]byte(frame.Data), &payload); err != nil {
		t.Fatalf("invalid SSE payload %q: %v", frame.Data, err)
	}
	return payload
}

func createSyncProject(t *testing.T, e *env, body string) {
	t.Helper()
	if r := e.apiCall(http.MethodPost, "/api/v1/projects", body, map[string]string{"Origin": issuer}); r.StatusCode != http.StatusCreated {
		t.Fatalf("create project failed: %d %s", r.StatusCode, readBody(r))
	}
}

func TestProjectHeadEndpointAuthorizationAndShape(t *testing.T) {
	e, dir, fs := newSyncEnv(t, studio.NewEventBus(), time.Second, time.Second)

	if r := e.apiCall(http.MethodGet, "/api/v1/projects/head-proj/head", "", nil); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated head = %d, want 401", r.StatusCode)
	}
	e.signedIn()
	if r := e.apiCall(http.MethodGet, "/api/v1/projects/-bad/head", "", nil); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid id head = %d, want 400", r.StatusCode)
	}
	if r := e.apiCall(http.MethodGet, "/api/v1/projects/missing/head", "", nil); r.StatusCode != http.StatusNotFound {
		t.Fatalf("missing head = %d, want 404", r.StatusCode)
	}

	createSyncProject(t, e, sampleProjectJSON("head-proj", "Head App", "frontend", "react", "", ""))
	resp := e.apiCall(http.MethodGet, "/api/v1/projects/head-proj/head", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("head status=%d body=%s", resp.StatusCode, readBody(resp))
	}
	var head map[string]any
	if err := json.Unmarshal([]byte(readBody(resp)), &head); err != nil {
		t.Fatal(err)
	}
	if head["projectId"] != "head-proj" || head["version"] != float64(1) || head["revision"] != float64(0) || head["treeDigest"] != "" {
		t.Fatalf("unexpected lowcode head: %v", head)
	}
	cursor, _ := head["cursor"].(string)
	epoch, _ := head["epoch"].(string)
	parsedEpoch, _, ok := studio.ParseCursor(cursor)
	if !ok || parsedEpoch != epoch || epoch == "" {
		t.Fatalf("invalid head cursor/epoch: %v", head)
	}
	// Read-only: a second head read does not advance the cursor.
	again := e.apiCall(http.MethodGet, "/api/v1/projects/head-proj/head", "", nil)
	var headAgain map[string]any
	_ = json.Unmarshal([]byte(readBody(again)), &headAgain)
	if headAgain["cursor"] != cursor {
		t.Fatalf("read-only head changed cursor: %v -> %v", cursor, headAgain["cursor"])
	}

	ctx := context.Background()
	src := sourcefiles.NewService(dir, nil)
	if _, err := src.InitBlank(ctx, "head-proj", "Head App", "owner"); err != nil {
		t.Fatalf("InitBlank: %v", err)
	}
	srcHead, err := src.Head(ctx, "head-proj")
	if err != nil {
		t.Fatal(err)
	}
	withSource := e.apiCall(http.MethodGet, "/api/v1/projects/head-proj/head", "", nil)
	var sourcePayload map[string]any
	_ = json.Unmarshal([]byte(readBody(withSource)), &sourcePayload)
	if sourcePayload["revision"] != float64(srcHead.Revision) || sourcePayload["treeDigest"] != srcHead.TreeDigest {
		t.Fatalf("head did not include source head: %v vs %+v", sourcePayload, srcHead)
	}

	now := time.Now().UTC()
	otherData := `{"id":"other-owned","name":"Other","description":"Desc","kind":"frontend","stackId":"react","colorId":"amber","updatedAt":1000,"ownerId":"someone-else","elements":[]}`
	if err := fs.CreateProject(ctx, &domain.Project{ID: "other-owned", Name: "Other", Kind: "frontend", StackID: "react", Data: otherData, OwnerID: "someone-else", UpdatedAt: now}); err != nil {
		t.Fatalf("CreateProject other: %v", err)
	}
	if r := e.apiCall(http.MethodGet, "/api/v1/projects/other-owned/head", "", nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("other-owned head = %d, want 403", r.StatusCode)
	}
	if r := e.apiCall(http.MethodGet, "/api/v1/projects/other-owned/events", "", nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("other-owned events = %d, want 403", r.StatusCode)
	}
}

func TestProjectEventsSSECursorResyncAndHeads(t *testing.T) {
	bus := studio.NewEventBus()
	e, _, _ := newSyncEnv(t, bus, 5*time.Second, 5*time.Second)
	e.signedIn()
	body := sampleProjectJSON("sse-sync", "SSE Sync", "frontend", "react", "", "")
	createSyncProject(t, e, body)
	baseURL := startSSEServer(t, e)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	respA, readerA := openSSEStream(t, e, ctx, baseURL, "/api/v1/projects/sse-sync/events", nil)
	defer func() { _ = respA.Body.Close() }()
	if respA.Header.Get("Cache-Control") != "no-cache, no-transform" || respA.Header.Get("X-Accel-Buffering") != "no" {
		t.Fatalf("missing SSE headers: cache=%q accel=%q", respA.Header.Get("Cache-Control"), respA.Header.Get("X-Accel-Buffering"))
	}
	connected := readSyncSSEFrame(t, readerA)
	if connected.Event != "connected" || connected.ID == "" {
		t.Fatalf("unexpected connected frame: %+v", connected)
	}
	connectedPayload := decodeFramePayload(t, connected)
	if connectedPayload["version"] != float64(1) {
		t.Fatalf("unexpected connected version: %v", connectedPayload)
	}
	if _, ok := connectedPayload["revision"]; !ok {
		t.Fatalf("connected payload missing revision: %s", connected.Data)
	}
	if _, ok := connectedPayload["treeDigest"]; !ok {
		t.Fatalf("connected payload missing treeDigest: %s", connected.Data)
	}
	if connectedPayload["cursor"] != connected.ID || connectedPayload["epoch"] == "" || connectedPayload["reset"] == true {
		t.Fatalf("unexpected connected fields: %s (id=%q)", connected.Data, connected.ID)
	}

	// A live mutation is delivered after connected with a monotonic cursor and matching id.
	saveResp := e.apiCall(http.MethodPut, "/api/v1/projects/sse-sync", body, map[string]string{"Origin": issuer})
	if saveResp.StatusCode != http.StatusOK {
		t.Fatalf("save failed: %d %s", saveResp.StatusCode, readBody(saveResp))
	}
	updated := readSyncSSEFrame(t, readerA)
	if updated.Event != "project.updated" || updated.ID == "" {
		t.Fatalf("unexpected update frame: %+v", updated)
	}
	updatePayload := decodeFramePayload(t, updated)
	if updatePayload["version"] != float64(2) || updatePayload["cursor"] != updated.ID {
		t.Fatalf("unexpected update payload: %s id=%q", updated.Data, updated.ID)
	}
	_, seqConnected, _ := studio.ParseCursor(connected.ID)
	_, seqUpdated, _ := studio.ParseCursor(updated.ID)
	if seqUpdated <= seqConnected {
		t.Fatalf("cursor did not advance: %q -> %q", connected.ID, updated.ID)
	}

	// Reconnecting with an older cursor triggers reset + resync_required with authoritative head.
	respB, readerB := openSSEStream(t, e, ctx, baseURL, "/api/v1/projects/sse-sync/events", map[string]string{"Last-Event-ID": connected.ID})
	defer func() { _ = respB.Body.Close() }()
	connectedB := readSyncSSEFrame(t, readerB)
	payloadB := decodeFramePayload(t, connectedB)
	if connectedB.Event != "connected" || payloadB["reset"] != true || payloadB["version"] != float64(2) {
		t.Fatalf("expected reset connected with latest head: %+v %s", connectedB, connectedB.Data)
	}
	// Stream A should also have seen the catalog.updated? No: catalog events are isolated from project streams.
	resync := readSyncSSEFrame(t, readerB)
	if resync.Event != "resync_required" || resync.ID != connectedB.ID {
		t.Fatalf("expected resync_required: %+v connected=%+v", resync, connectedB)
	}
	resyncPayload := decodeFramePayload(t, resync)
	if resyncPayload["reason"] != "gap" || resyncPayload["version"] != float64(2) || resyncPayload["cursor"] != resync.ID {
		t.Fatalf("unexpected resync payload: %s", resync.Data)
	}

	// Invalid cursor and old epoch also reset with explicit reason.
	respInvalid, readerInvalid := openSSEStream(t, e, ctx, baseURL, "/api/v1/projects/sse-sync/events", map[string]string{"Last-Event-ID": "bogus"})
	defer func() { _ = respInvalid.Body.Close() }()
	connectedInvalid := readSyncSSEFrame(t, readerInvalid)
	if decodeFramePayload(t, connectedInvalid)["reset"] != true {
		t.Fatalf("invalid cursor connected should reset: %s", connectedInvalid.Data)
	}
	resyncInvalid := readSyncSSEFrame(t, readerInvalid)
	if resyncInvalid.Event != "resync_required" || decodeFramePayload(t, resyncInvalid)["reason"] != "invalid_cursor" {
		t.Fatalf("unexpected invalid cursor resync: %+v %s", resyncInvalid, resyncInvalid.Data)
	}
	respEpoch, readerEpoch := openSSEStream(t, e, ctx, baseURL, "/api/v1/projects/sse-sync/events", map[string]string{"Last-Event-ID": "deadbeef:1"})
	defer func() { _ = respEpoch.Body.Close() }()
	connectedEpoch := readSyncSSEFrame(t, readerEpoch)
	if decodeFramePayload(t, connectedEpoch)["reset"] != true {
		t.Fatalf("old epoch connected should reset: %s", connectedEpoch.Data)
	}
	resyncEpoch := readSyncSSEFrame(t, readerEpoch)
	if resyncEpoch.Event != "resync_required" || decodeFramePayload(t, resyncEpoch)["reason"] != "epoch_mismatch" {
		t.Fatalf("unexpected epoch resync: %+v %s", resyncEpoch, resyncEpoch.Data)
	}

	// Reconnecting with the current cursor does not reset; the next live event is delivered normally.
	respCurrent, readerCurrent := openSSEStream(t, e, ctx, baseURL, "/api/v1/projects/sse-sync/events", map[string]string{"Last-Event-ID": connectedB.ID})
	defer func() { _ = respCurrent.Body.Close() }()
	connectedCurrent := readSyncSSEFrame(t, readerCurrent)
	if connectedCurrent.Event != "connected" || decodeFramePayload(t, connectedCurrent)["reset"] == true {
		t.Fatalf("current cursor should not reset: %+v %s", connectedCurrent, connectedCurrent.Data)
	}
	publishResp := e.apiCall(http.MethodPut, "/api/v1/projects/sse-sync", body, map[string]string{"Origin": issuer})
	if publishResp.StatusCode != http.StatusOK {
		t.Fatalf("second save failed: %d", publishResp.StatusCode)
	}
	next := readSyncSSEFrame(t, readerCurrent)
	if next.Event != "project.updated" {
		t.Fatalf("expected project.updated after current-cursor connect, got %+v", next)
	}
}

func TestProjectEventsVisibleHeadsHeartbeat(t *testing.T) {
	e, dir, _ := newSyncEnv(t, studio.NewEventBus(), 60*time.Millisecond, 5*time.Second)
	e.signedIn()
	createSyncProject(t, e, sampleProjectJSON("sse-heads", "SSE Heads", "frontend", "react", "", ""))
	ctx := context.Background()
	src := sourcefiles.NewService(dir, nil)
	if _, err := src.InitBlank(ctx, "sse-heads", "SSE Heads", "owner"); err != nil {
		t.Fatalf("InitBlank: %v", err)
	}
	srcHead, err := src.Head(ctx, "sse-heads")
	if err != nil {
		t.Fatal(err)
	}
	baseURL := startSSEServer(t, e)
	streamCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	resp, reader := openSSEStream(t, e, streamCtx, baseURL, "/api/v1/projects/sse-heads/events", nil)
	defer func() { _ = resp.Body.Close() }()
	connected := readSyncSSEFrame(t, reader)
	if connected.Event != "connected" {
		t.Fatalf("expected connected, got %+v", connected)
	}
	if decodeFramePayload(t, connected)["revision"] != float64(srcHead.Revision) {
		t.Fatalf("connected did not include source head: %s", connected.Data)
	}
	heads := readSyncSSEFrame(t, reader)
	if heads.Event != "heads" || heads.ID == "" {
		t.Fatalf("expected visible heads heartbeat frame, got %+v", heads)
	}
	payload := decodeFramePayload(t, heads)
	if payload["type"] != "heads" || payload["version"] != float64(1) || payload["revision"] != float64(srcHead.Revision) || payload["treeDigest"] != srcHead.TreeDigest || payload["cursor"] != heads.ID {
		t.Fatalf("unexpected heads payload: %s", heads.Data)
	}
}

func TestCatalogEventsStreamAndNoProjectIDLeak(t *testing.T) {
	bus := studio.NewEventBus()
	e, _, _ := newSyncEnv(t, bus, 5*time.Second, 5*time.Second)
	if r := e.apiCall(http.MethodGet, "/api/v1/catalog/events", "", nil); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated catalog events = %d, want 401", r.StatusCode)
	}
	e.signedIn()
	createSyncProject(t, e, sampleProjectJSON("cat-stream-one", "Cat One", "frontend", "react", "", ""))
	baseURL := startSSEServer(t, e)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	resp, reader := openSSEStream(t, e, ctx, baseURL, "/api/v1/catalog/events", nil)
	defer func() { _ = resp.Body.Close() }()
	connected := readSyncSSEFrame(t, reader)
	if connected.Event != "connected" || connected.ID == "" {
		t.Fatalf("unexpected catalog connected: %+v", connected)
	}
	connectedPayload := decodeFramePayload(t, connected)
	if pid, _ := connectedPayload["projectId"].(string); pid != "" {
		t.Fatalf("catalog connected leaked project id: %s", connected.Data)
	}
	if strings.Contains(connected.Data, "cat-stream-one") {
		t.Fatalf("catalog connected leaked project id: %s", connected.Data)
	}

	createSyncProject(t, e, sampleProjectJSON("cat-stream-two", "Cat Two", "frontend", "react", "", ""))
	evt := readSyncSSEFrame(t, reader)
	if evt.Event != "catalog.updated" || evt.ID == "" {
		t.Fatalf("expected catalog.updated frame, got %+v", evt)
	}
	payload := decodeFramePayload(t, evt)
	if pid, _ := payload["projectId"].(string); pid != "" {
		t.Fatalf("catalog.updated leaked projectId: %s", evt.Data)
	}
	if payload["resource"] != "catalog" || payload["generation"] == nil {
		t.Fatalf("unexpected catalog.updated payload: %s", evt.Data)
	}
	for _, id := range []string{"cat-stream-one", "cat-stream-two"} {
		if strings.Contains(evt.Data, id) {
			t.Fatalf("catalog.updated leaked project id %q: %s", id, evt.Data)
		}
	}

	// Catalog stream must not receive project.updated events; a delete emits another minimal catalog.updated.
	if r := e.apiCall(http.MethodDelete, "/api/v1/projects/cat-stream-two", "{}", map[string]string{"Origin": issuer}); r.StatusCode != http.StatusNoContent {
		t.Fatalf("delete project failed: %d %s", r.StatusCode, readBody(r))
	}
	deleteEvt := readSyncSSEFrame(t, reader)
	if deleteEvt.Event != "catalog.updated" {
		t.Fatalf("expected catalog.updated after delete, got %+v", deleteEvt)
	}
	if strings.Contains(deleteEvt.Data, "cat-stream-two") || strings.Contains(deleteEvt.Data, "cat-stream-one") {
		t.Fatalf("delete catalog.updated leaked project id: %s", deleteEvt.Data)
	}
}

func waitForStreamToClose(t *testing.T, reader *bufio.Reader) {
	t.Helper()
	done := make(chan error, 1)
	go func() {
		for {
			_, err := reader.ReadString('\n')
			if err != nil {
				done <- err
				return
			}
		}
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("stream did not close after auth/project revocation")
	}
}

func TestSSEStreamClosesOnLogoutAndProjectDeletion(t *testing.T) {
	e, _, _ := newSyncEnv(t, studio.NewEventBus(), 5*time.Second, 50*time.Millisecond)
	e.signedIn()
	createSyncProject(t, e, sampleProjectJSON("sse-revoke", "Revoke", "frontend", "react", "", ""))
	baseURL := startSSEServer(t, e)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	resp, reader := openSSEStream(t, e, ctx, baseURL, "/api/v1/projects/sse-revoke/events", nil)
	defer func() { _ = resp.Body.Close() }()
	if frame := readSyncSSEFrame(t, reader); frame.Event != "connected" {
		t.Fatalf("expected connected: %+v", frame)
	}
	logout := e.apiCall(http.MethodPost, "/api/v1/auth/logout", "{}", map[string]string{"Origin": issuer})
	if logout.StatusCode != http.StatusOK {
		t.Fatalf("logout failed: %d %s", logout.StatusCode, readBody(logout))
	}
	waitForStreamToClose(t, reader)

	// Re-sign in and verify project deletion terminates an open stream.
	e.signedIn()
	createSyncProject(t, e, sampleProjectJSON("sse-delete", "Delete", "frontend", "react", "", ""))
	resp2, reader2 := openSSEStream(t, e, ctx, baseURL, "/api/v1/projects/sse-delete/events", nil)
	defer func() { _ = resp2.Body.Close() }()
	if frame := readSyncSSEFrame(t, reader2); frame.Event != "connected" {
		t.Fatalf("expected connected: %+v", frame)
	}
	del := e.apiCall(http.MethodDelete, "/api/v1/projects/sse-delete", "{}", map[string]string{"Origin": issuer})
	if del.StatusCode != http.StatusNoContent {
		t.Fatalf("delete failed: %d %s", del.StatusCode, readBody(del))
	}
	waitForStreamToClose(t, reader2)

	// Catalog stream also closes when the session is logged out.
	createSyncProject(t, e, sampleProjectJSON("sse-cat-logout", "Cat Logout", "frontend", "react", "", ""))
	respCat, readerCat := openSSEStream(t, e, ctx, baseURL, "/api/v1/catalog/events", nil)
	defer func() { _ = respCat.Body.Close() }()
	if frame := readSyncSSEFrame(t, readerCat); frame.Event != "connected" {
		t.Fatalf("expected catalog connected: %+v", frame)
	}
	logout2 := e.apiCall(http.MethodPost, "/api/v1/auth/logout", "{}", map[string]string{"Origin": issuer})
	if logout2.StatusCode != http.StatusOK {
		t.Fatalf("logout2 failed: %d", logout2.StatusCode)
	}
	waitForStreamToClose(t, readerCat)
}

func assertNoBusEvent(t *testing.T, ch <-chan studio.ProjectEvent, label string) {
	t.Helper()
	select {
	case evt := <-ch:
		t.Fatalf("unexpected event (%s): %+v", label, evt)
	case <-time.After(40 * time.Millisecond):
	}
}

func TestFailedHTTPMutationsNoEventsAndArtifactResourceEvent(t *testing.T) {
	bus := studio.NewEventBus()
	e, dir, _ := newSyncEnv(t, bus, 5*time.Second, 5*time.Second)
	e.signedIn()
	body := sampleProjectJSON("events-fail", "Events Fail", "frontend", "react", "", "")
	createSyncProject(t, e, body)
	projectCh, unsubProject := bus.Subscribe("events-fail")
	defer unsubProject()
	catalogCh, unsubCatalog := bus.SubscribeCatalog()
	defer unsubCatalog()

	// Failed create (duplicate), stale save, invalid delete: none may publish.
	if r := e.apiCall(http.MethodPost, "/api/v1/projects", body, map[string]string{"Origin": issuer}); r.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate create = %d, want 409", r.StatusCode)
	}
	assertNoBusEvent(t, projectCh, "duplicate create project")
	assertNoBusEvent(t, catalogCh, "duplicate create catalog")
	if r := e.apiCall(http.MethodPut, "/api/v1/projects/events-fail", body, map[string]string{"Origin": issuer, "If-Match": `"v99"`}); r.StatusCode != http.StatusConflict {
		t.Fatalf("stale save = %d, want 409", r.StatusCode)
	}
	assertNoBusEvent(t, projectCh, "stale save project")
	assertNoBusEvent(t, catalogCh, "stale save catalog")
	if r := e.apiCall(http.MethodDelete, "/api/v1/projects/missing-delete", "{}", map[string]string{"Origin": issuer}); r.StatusCode != http.StatusNotFound {
		t.Fatalf("missing delete = %d, want 404", r.StatusCode)
	}
	assertNoBusEvent(t, catalogCh, "missing delete catalog")

	// Artifact deletion publishes resource.updated only after success.
	hcPayload := `{"id":"art-sync","name":"Artifact Sync","kind":"general","stackId":"media","authoringMode":"highcode","colorId":"blue","elements":[]}`
	createSyncProject(t, e, hcPayload)
	ctx := context.Background()
	src := sourcefiles.NewService(dir, nil)
	rev, err := src.ApplyChangeset(ctx, "art-sync", sourcefiles.ChangesetRequest{
		ExpectedRevision: 1,
		Message:          "init",
		Author:           "owner",
		Source:           "test",
		Ops:              []sourcefiles.ChangeOp{{Op: "upsert", Path: "README.md", Content: "hi"}},
	})
	if err != nil {
		t.Fatalf("ApplyChangeset: %v", err)
	}
	reg := execbroker.NewArtifactRegistry(src, filepath.Join(dir, ".execbroker"), execbroker.DefaultArtifactPolicy())
	workDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(workDir, "icon.svg"), []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), 0o600); err != nil {
		t.Fatal(err)
	}
	collected, err := reg.CollectFromJob(ctx, execbroker.JobRecord{
		ID: "job-art-sync", ProjectID: "art-sync", Revision: rev.Revision, TreeDigest: rev.TreeDigest, TaskID: "make:build", Actor: "admin",
	}, workDir, execbroker.DeclaredArtifactTarget{
		Name: "build", Outputs: []execbroker.DeclaredArtifactOutput{{Path: "icon.svg", Label: "Icon"}},
	})
	if err != nil || len(collected) != 1 {
		t.Fatalf("CollectFromJob: err=%v collected=%v", err, collected)
	}
	artCh, unsubArt := bus.Subscribe("art-sync")
	defer unsubArt()
	delArt := e.apiCall(http.MethodDelete, "/api/v1/projects/art-sync/ide/artifacts/"+collected[0].ID, "{}", map[string]string{"Origin": issuer})
	if delArt.StatusCode != http.StatusOK {
		t.Fatalf("artifact delete = %d %s", delArt.StatusCode, readBody(delArt))
	}
	select {
	case evt := <-artCh:
		if evt.Type != "resource.updated" || evt.Resource != "artifacts" || evt.ProjectID != "art-sync" || evt.Source != "http" {
			t.Fatalf("unexpected artifact resource event: %+v", evt)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for artifact resource.updated")
	}
	failedDel := e.apiCall(http.MethodDelete, "/api/v1/projects/art-sync/ide/artifacts/missing-artifact", "{}", map[string]string{"Origin": issuer})
	if failedDel.StatusCode < 400 {
		t.Fatalf("missing artifact delete = %d, want error", failedDel.StatusCode)
	}
	assertNoBusEvent(t, artCh, "failed artifact delete")
}

func TestHeadAndSSEIncludeIndependentResourceFingerprintsFromExternalProcess(t *testing.T) {
	bus := studio.NewEventBus()
	e, dir, _ := newSyncEnv(t, bus, 60*time.Millisecond, 5*time.Second)
	e.signedIn()
	body := `{"id":"res-head","name":"Resources Head","kind":"general","stackId":"blank","authoringMode":"highcode","colorId":"green","elements":[]}`
	createSyncProject(t, e, body)

	readHead := func() map[string]any {
		t.Helper()
		resp := e.apiCall(http.MethodGet, "/api/v1/projects/res-head/head", "", nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("head status=%d body=%s", resp.StatusCode, readBody(resp))
		}
		var payload map[string]any
		if err := json.Unmarshal([]byte(readBody(resp)), &payload); err != nil {
			t.Fatal(err)
		}
		return payload
	}
	resourcesOf := func(payload map[string]any) map[string]any {
		t.Helper()
		raw, ok := payload["resources"].(map[string]any)
		if !ok {
			t.Fatalf("head missing resources map: %v", payload)
		}
		for _, key := range []string{"dependencies", "reports", "handoff", "artifacts"} {
			if _, exists := raw[key]; !exists {
				t.Fatalf("resources map missing %q: %v", key, raw)
			}
		}
		return raw
	}

	before := readHead()
	beforeResources := resourcesOf(before)
	for _, key := range []string{"dependencies", "reports", "handoff", "artifacts"} {
		if beforeResources[key] != "" {
			t.Fatalf("expected empty initial %s fingerprint, got %v", key, beforeResources[key])
		}
	}

	watcher := store.NewProjectWatcher(dir, bus, time.Hour)
	watcher.PollOnce() // baseline before mutations

	ctx := context.Background()
	externalSrc := sourcefiles.NewService(dir, nil)
	srcHead, err := externalSrc.Head(ctx, "res-head")
	if err != nil || !srcHead.Exists {
		t.Fatalf("external source head: %+v err=%v", srcHead, err)
	}
	rep, err := externalSrc.SubmitReport(ctx, "res-head", "external-agent", sourcefiles.AgentReportInput{
		Revision: srcHead.Revision, TreeDigest: srcHead.TreeDigest,
		TaskName: "focused", Status: "skipped", Summary: "external report observation",
	})
	if err != nil {
		t.Fatalf("external SubmitReport: %v", err)
	}
	if _, err := externalSrc.UpdateHandoff(ctx, "res-head", "external-agent", sourcefiles.HandoffUpdate{
		ExpectedRevision: srcHead.Revision, ExpectedTreeDigest: srcHead.TreeDigest, Progress: "external handoff",
	}); err != nil {
		t.Fatalf("external UpdateHandoff: %v", err)
	}
	reg := execbroker.NewArtifactRegistry(externalSrc, filepath.Join(dir, ".execbroker"), execbroker.DefaultArtifactPolicy())
	workDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(workDir, "note.txt"), []byte("external artifact"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.CollectFromJob(ctx, execbroker.JobRecord{
		ID: "job-res-head", ProjectID: "res-head", Revision: srcHead.Revision, TreeDigest: srcHead.TreeDigest, TaskID: "make:build", Actor: "external",
	}, workDir, execbroker.DeclaredArtifactTarget{
		Name: "build", Outputs: []execbroker.DeclaredArtifactOutput{{Path: "note.txt", Label: "Note"}},
	}); err != nil {
		t.Fatalf("external CollectFromJob: %v", err)
	}

	after := readHead()
	afterResources := resourcesOf(after)
	if after["version"] != before["version"] || after["revision"] != before["revision"] {
		t.Fatalf("external resource mutation must not bump model/source: before=%v after=%v", before, after)
	}
	for _, key := range []string{"reports", "handoff", "artifacts"} {
		value, _ := afterResources[key].(string)
		if value == "" || value == beforeResources[key] {
			t.Fatalf("external %s mutation did not change authoritative fingerprint: %v", key, afterResources[key])
		}
	}
	if rep.Revision != srcHead.Revision {
		t.Fatalf("unexpected report revision: %+v", rep)
	}

	// Open the stream after baseline, then let the watcher observe the external writes.
	baseURL := startSSEServer(t, e)
	streamCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	resp, reader := openSSEStream(t, e, streamCtx, baseURL, "/api/v1/projects/res-head/events", nil)
	defer func() { _ = resp.Body.Close() }()
	connected := readSyncSSEFrame(t, reader)
	if connected.Event != "connected" {
		t.Fatalf("expected connected, got %+v", connected)
	}
	connectedResources, _ := decodeFramePayload(t, connected)["resources"].(map[string]any)
	if connectedResources == nil || connectedResources["reports"] != afterResources["reports"] || connectedResources["handoff"] != afterResources["handoff"] || connectedResources["artifacts"] != afterResources["artifacts"] {
		t.Fatalf("connected resources mismatch: %s", connected.Data)
	}
	heads := readSyncSSEFrame(t, reader)
	headsPayload := decodeFramePayload(t, heads)
	if heads.Event != "heads" || headsPayload["resources"] == nil {
		t.Fatalf("heads missing resources: %+v", heads)
	}

	// A fresh external report write detected by the watcher publishes SSE resource.updated.
	watcher.PollOnce() // align watcher baseline with post-mutation state (catch-up event queued)
	for {
		frame := readSyncSSEFrame(t, reader)
		payload := decodeFramePayload(t, frame)
		if frame.Event == "resource.updated" {
			if payload["resource"] != "reports" || payload["fingerprint"] != afterResources["reports"] || payload["source"] != "external" {
				t.Fatalf("unexpected catch-up resource event: %s", frame.Data)
			}
			break
		}
	}
	rep2, err := externalSrc.SubmitReport(ctx, "res-head", "external-agent", sourcefiles.AgentReportInput{
		Revision: srcHead.Revision, TreeDigest: srcHead.TreeDigest,
		TaskName: "focused-2", Status: "skipped", Summary: "second external report observation",
	})
	if err != nil {
		t.Fatalf("second external SubmitReport: %v", err)
	}
	watcher.PollOnce()
	var resourceFrame syncSSEFrame
	deadline := time.After(3 * time.Second)
	for {
		frame := readSyncSSEFrame(t, reader)
		if frame.Event == "resource.updated" {
			payload := decodeFramePayload(t, frame)
			if payload["resource"] == "reports" && payload["fingerprint"] != afterResources["reports"] {
				resourceFrame = frame
				break
			}
		}
		select {
		case <-deadline:
			t.Fatal("timed out waiting for external report resource.updated")
		default:
		}
	}
	resourcePayload := decodeFramePayload(t, resourceFrame)
	if resourcePayload["fingerprint"] == "" || resourcePayload["source"] != "external" {
		t.Fatalf("unexpected report resource event: %s", resourceFrame.Data)
	}
	newHead := readHead()
	newResources := resourcesOf(newHead)
	if newResources["reports"] != resourcePayload["fingerprint"] || newResources["reports"] == afterResources["reports"] {
		t.Fatalf("head/report fingerprint mismatch after second report: head=%v event=%v", newResources["reports"], resourcePayload["fingerprint"])
	}
	if rep2.Revision != srcHead.Revision {
		t.Fatalf("unexpected second report revision: %+v", rep2)
	}
}
