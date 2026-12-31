package httpapi_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
)

func TestInstanceGlobalOperationsAdminPolicyAcrossEntrypointsAndRetryDemotion(t *testing.T) {
	fake := &fakeSandbox{}
	admins := []string{configEmail}
	e := newEnv(t, httpapi.Options{Sandbox: fake, InstanceAdmins: admins})
	e.signedIn()
	hdr := map[string]string{"Origin": issuer}

	// Admin positive path across every equivalent instance-global HTTP entrypoint.
	if r := e.apiCall("POST", "/api/v1/connectors/postgres/install", "{}", hdr); r.StatusCode != http.StatusOK {
		t.Fatalf("admin connector install: %d %s", r.StatusCode, readBody(r))
	}
	if r := e.apiCall("POST", "/api/v1/connectors/postgres/skip", "{}", hdr); r.StatusCode != http.StatusOK {
		t.Fatalf("admin connector skip: %d %s", r.StatusCode, readBody(r))
	}
	if r := e.apiCall("POST", "/api/v1/toolchains/nodejs/install", `{}`, hdr); r.StatusCode != http.StatusOK {
		t.Fatalf("admin toolchain install: %d %s", r.StatusCode, readBody(r))
	}
	if r := e.apiCall("POST", "/api/v1/dependencies/operations", `{"kind":"connector","targetId":"postgres","action":"repair"}`, hdr); r.StatusCode != http.StatusAccepted {
		t.Fatalf("admin dependency operation start: %d %s", r.StatusCode, readBody(r))
	}
	if r := e.apiCall("POST", "/api/v1/dependencies/operations/op-existing/retry", `{}`, hdr); r.StatusCode != http.StatusAccepted {
		t.Fatalf("admin dependency operation retry: %d %s", r.StatusCode, readBody(r))
	}
	if len(fake.installs) != 1 || len(fake.skips) != 1 || len(fake.toolchainInstalls) != 1 || len(fake.depStarts) != 2 || len(fake.depRetries) != 1 {
		t.Fatalf("admin side-effect counts unexpected: installs=%d skips=%d toolchains=%d depStarts=%d depRetries=%d", len(fake.installs), len(fake.skips), len(fake.toolchainInstalls), len(fake.depStarts), len(fake.depRetries))
	}

	// Two-principal negative checks: a non-admin is refused before any sandbox side effect.
	ctx := context.Background()
	nonAdmin := &domain.User{ID: "non-admin-ops", Email: "nonadmin@example.com", Name: "Non Admin", PasswordHash: "x"}
	if err := e.repo.CreateUser(ctx, nonAdmin); err != nil {
		t.Fatal(err)
	}
	nonAdminCookie, _, err := e.svc.CreateSession(ctx, nonAdmin.ID)
	if err != nil {
		t.Fatal(err)
	}
	adminCookie := e.jar["mawam_session"]
	e.jar["mawam_session"] = nonAdminCookie
	beforeInstalls, beforeSkips, beforeToolchains, beforeStarts, beforeRetries := len(fake.installs), len(fake.skips), len(fake.toolchainInstalls), len(fake.depStarts), len(fake.depRetries)
	for _, tc := range []struct {
		path string
		body string
	}{
		{"/api/v1/connectors/postgres/install", "{}"},
		{"/api/v1/connectors/postgres/skip", "{}"},
		{"/api/v1/toolchains/nodejs/install", "{}"},
		{"/api/v1/dependencies/operations", `{"kind":"connector","targetId":"postgres","action":"repair"}`},
		{"/api/v1/dependencies/operations/op-existing/retry", "{}"},
	} {
		r := e.apiCall("POST", tc.path, tc.body, hdr)
		if r.StatusCode != http.StatusForbidden || !strings.Contains(readBody(r), "instance_admin_required") {
			t.Fatalf("non-admin %s: got %d, want 403 instance_admin_required", tc.path, r.StatusCode)
		}
	}
	if len(fake.installs) != beforeInstalls || len(fake.skips) != beforeSkips || len(fake.toolchainInstalls) != beforeToolchains || len(fake.depStarts) != beforeStarts || len(fake.depRetries) != beforeRetries {
		t.Fatal("denied non-admin global operations must not reach the sandbox")
	}

	// Retry after privilege change: an operation started by an admin cannot be retried
	// once that principal is removed from the instance administrator allowlist.
	e.jar["mawam_session"] = adminCookie
	admins[0] = "different-admin@example.com"
	beforeStarts, beforeRetries = len(fake.depStarts), len(fake.depRetries)
	if r := e.apiCall("POST", "/api/v1/dependencies/operations/op-existing/retry", `{}`, hdr); r.StatusCode != http.StatusForbidden || !strings.Contains(readBody(r), "instance_admin_required") {
		t.Fatalf("demoted admin retry: got %d, want 403 instance_admin_required", r.StatusCode)
	}
	if r := e.apiCall("POST", "/api/v1/dependencies/operations", `{"kind":"connector","targetId":"postgres","action":"repair"}`, hdr); r.StatusCode != http.StatusForbidden {
		t.Fatalf("demoted admin start: got %d, want 403", r.StatusCode)
	}
	if len(fake.depStarts) != beforeStarts || len(fake.depRetries) != beforeRetries {
		t.Fatal("demoted admin operations must not reach the sandbox")
	}
}
