package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/dependency"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
)

// r74ManagerSandbox exposes the real dependency manager through the sandbox interface so tests
// exercise authenticated HTTP actor propagation and operation privacy end to end.
type r74ManagerSandbox struct {
	*fakeSandbox
	mgr *dependency.Manager
}

func (m *r74ManagerSandbox) StartDependencyOperation(ctx context.Context, req dependency.Request) (dependency.Operation, error) {
	actor := dependency.ActorFromContext(ctx)
	var op dependency.Operation
	var created bool
	var derr *dependency.Error
	if actor != "" {
		op, created, derr = m.mgr.Submit(req, actor)
	} else {
		op, created, derr = m.mgr.Submit(req)
	}
	_ = created
	if derr != nil {
		return dependency.Operation{}, derr
	}
	return op, nil
}

func (m *r74ManagerSandbox) ListDependencyOperations(ctx context.Context, kind dependency.Kind, targetID string, limit int) ([]dependency.Operation, error) {
	actor := dependency.ActorFromContext(ctx)
	var items []dependency.Operation
	var derr *dependency.Error
	if actor != "" {
		items, derr = m.mgr.List(kind, targetID, limit, actor)
	} else {
		items, derr = m.mgr.List(kind, targetID, limit)
	}
	if derr != nil {
		return nil, derr
	}
	return items, nil
}

func (m *r74ManagerSandbox) GetDependencyOperation(ctx context.Context, id string, after int64) (dependency.Operation, error) {
	actor := dependency.ActorFromContext(ctx)
	var op dependency.Operation
	var derr *dependency.Error
	if actor != "" {
		op, derr = m.mgr.Get(id, after, true, actor)
	} else {
		op, derr = m.mgr.Get(id, after, true)
	}
	if derr != nil {
		return dependency.Operation{}, derr
	}
	return op, nil
}

func (m *r74ManagerSandbox) RetryDependencyOperation(ctx context.Context, id string) (dependency.Operation, error) {
	actor := dependency.ActorFromContext(ctx)
	var op dependency.Operation
	var created bool
	var derr *dependency.Error
	if actor != "" {
		op, created, derr = m.mgr.Retry(id, actor)
	} else {
		op, created, derr = m.mgr.Retry(id)
	}
	_ = created
	if derr != nil {
		return dependency.Operation{}, derr
	}
	return op, nil
}

func TestDependencyOperationsAreActorPrivateAndLogsRedactedOverHTTP(t *testing.T) {
	started := make(chan struct{}, 1)
	const secret = "http-super-secret-token-456"
	runner := func(ctx context.Context, req dependency.Request, rep dependency.Reporter) (dependency.Result, *dependency.Error) {
		rep.Event("info", "Authorization: Bearer "+secret)
		rep.Event("info", "working on "+req.TargetID)
		select {
		case started <- struct{}{}:
		default:
		}
		<-ctx.Done()
		return dependency.Result{}, dependency.New(dependency.CodeInterrupted, dependency.PhaseDownload, "canceled", "", true, ctx.Err())
	}
	mgr, err := dependency.NewManager(t.TempDir(), func(req dependency.Request) (dependency.Request, string, *dependency.Error) {
		if err := dependency.ValidateRequest(req); err != nil {
			return req, "", err
		}
		if req.TargetID != "sqlite" && req.TargetID != "nodejs" {
			return req, "", dependency.New(dependency.CodeUnknownTarget, dependency.PhasePreflight, "unknown", "choose a catalog item", false, nil)
		}
		return req, "1.0.0", nil
	}, runner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = mgr.Close(ctx)
	})
	ms := &r74ManagerSandbox{fakeSandbox: &fakeSandbox{}, mgr: mgr}
	e := newEnv(t, httpapi.Options{Sandbox: ms})
	e.signedIn()
	jarA := e.jar["mawam_session"]

	start := e.apiCall("POST", "/api/v1/dependencies/operations",
		`{"kind":"toolchain","targetId":"sqlite","action":"install"}`,
		map[string]string{"Origin": issuer, "Content-Type": "application/json"})
	if start.StatusCode != http.StatusAccepted {
		t.Fatalf("actor A start: %d %s", start.StatusCode, readBody(start))
	}
	var opA dependency.Operation
	if err := json.Unmarshal([]byte(readBody(start)), &opA); err != nil || opA.ID == "" || opA.ActorID == "" {
		t.Fatalf("invalid actor A operation response: %+v err=%v", opA, err)
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("runner did not start")
	}

	// Actor A can read their own sanitized operation while it is active.
	detail := e.apiCall("GET", "/api/v1/dependencies/operations/"+opA.ID, "", nil)
	bodyA := readBody(detail)
	if detail.StatusCode != http.StatusOK || !strings.Contains(bodyA, `"id":"`+opA.ID+`"`) || !strings.Contains(bodyA, "***") {
		t.Fatalf("actor A detail missing sanitized event: %d %s", detail.StatusCode, bodyA)
	}
	if strings.Contains(bodyA, secret) {
		t.Fatalf("actor A detail leaked secret: %s", bodyA)
	}

	// Actor B (second authenticated identity) cannot list, read, retry or dedupe A's operation.
	ctx := context.Background()
	userB := &domain.User{ID: "ops-user-b", Email: "ops-user-b@example.com", Name: "Ops B"}
	if err := e.repo.CreateUser(ctx, userB); err != nil {
		t.Fatal(err)
	}
	sessionB, _, err := e.svc.CreateSession(ctx, userB.ID)
	if err != nil {
		t.Fatal(err)
	}
	e.jar["mawam_session"] = sessionB

	listB := e.apiCall("GET", "/api/v1/dependencies/operations", "", nil)
	if listB.StatusCode != http.StatusOK || strings.TrimSpace(readBody(listB)) != "[]" {
		t.Fatalf("actor B list must be empty: %d %s", listB.StatusCode, readBody(listB))
	}
	getB := e.apiCall("GET", "/api/v1/dependencies/operations/"+opA.ID, "", nil)
	bodyB := readBody(getB)
	if getB.StatusCode != http.StatusNotFound || !strings.Contains(bodyB, `"code":"operation_not_found"`) || strings.Contains(bodyB, secret) || strings.Contains(bodyB, "working on") {
		t.Fatalf("actor B get must be hidden 404 without details: %d %s", getB.StatusCode, bodyB)
	}
	retryB := e.apiCall("POST", "/api/v1/dependencies/operations/"+opA.ID+"/retry", `{}`, map[string]string{"Origin": issuer, "Content-Type": "application/json"})
	if retryB.StatusCode != http.StatusForbidden || !strings.Contains(readBody(retryB), "instance_admin_required") {
		t.Fatalf("non-admin actor B retry must fail closed with 403 instance_admin_required: %d", retryB.StatusCode)
	}
	conflictB := e.apiCall("POST", "/api/v1/dependencies/operations",
		`{"kind":"toolchain","targetId":"sqlite","action":"install"}`,
		map[string]string{"Origin": issuer, "Content-Type": "application/json"})
	conflictBody := readBody(conflictB)
	if conflictB.StatusCode != http.StatusForbidden || !strings.Contains(conflictBody, "instance_admin_required") || strings.Contains(conflictBody, secret) || strings.Contains(conflictBody, "working on") {
		t.Fatalf("non-admin actor B start must fail closed with 403 instance_admin_required: %d %s", conflictB.StatusCode, conflictBody)
	}

	// Actor A still owns the operation after switching sessions back.
	e.jar["mawam_session"] = jarA
	listA := e.apiCall("GET", "/api/v1/dependencies/operations", "", nil)
	if listA.StatusCode != http.StatusOK || !strings.Contains(readBody(listA), `"id":"`+opA.ID+`"`) {
		t.Fatalf("actor A list missing operation: %d", listA.StatusCode)
	}
}

type r74CloseRecordingSandbox struct {
	*fakeSandbox
	once   sync.Once
	closed chan struct{}
}

func (c *r74CloseRecordingSandbox) Close(context.Context) error {
	c.once.Do(func() { close(c.closed) })
	return nil
}

func TestHTTPServerShutdownHookClosesSandboxOperations(t *testing.T) {
	sb := &r74CloseRecordingSandbox{fakeSandbox: &fakeSandbox{}, closed: make(chan struct{})}
	e := newEnv(t, httpapi.Options{Sandbox: sb})
	_ = e.app.Shutdown()
	select {
	case <-sb.closed:
	case <-time.After(2 * time.Second):
		t.Fatal("HTTP shutdown hook did not close sandbox dependency operations")
	}
}
