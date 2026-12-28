package httpapi_test

import (
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/launch"
)

func TestRuntimeIdentityChallengeResponseAndShutdownControl(t *testing.T) {
	nexus := newFakeNexus(t)
	now := time.Now().UTC()
	inst := launch.Instance{
		InstanceID: "instance-runtime-test-1234567890",
		Token:      "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		PID:        12345,
		ProcessID:  "test-process",
		Owner:      "desktop:test",
		ProfileID:  "profile-test",
		Version:    "0.0.0-dev",
		Revision:   "abc123",
		Issuer:     desktopIssuer,
		BindHost:   "127.0.0.1",
		Port:       "8787",
		StartedAt:  now,
	}
	identity := inst.Identity()
	var shutdownCalls atomic.Int32
	app := newDesktopHTTPEnv(t, nexus, httpapi.Options{
		RuntimeIdentity: &identity,
		RuntimeToken:    inst.Token,
		RuntimeShutdown: func() { shutdownCalls.Add(1) },
	})

	// Missing/invalid challenge or secret-bearing legacy token header never verifies.
	missing := requestApp(t, app, cookieJar{}, http.MethodGet, launch.IdentityPath, "", nil)
	if missing.StatusCode != http.StatusNotFound {
		t.Fatalf("identity without challenge = %d, want 404", missing.StatusCode)
	}
	legacy := requestApp(t, app, cookieJar{}, http.MethodGet, launch.IdentityPath, "", map[string]string{"X-Mawam-Runtime-Token": inst.Token})
	if legacy.StatusCode != http.StatusNotFound {
		t.Fatalf("identity with legacy secret header = %d, want 404", legacy.StatusCode)
	}
	challenge, _ := launch.RandomHex(32)
	resp := requestApp(t, app, cookieJar{}, http.MethodGet, launch.IdentityPath, "", map[string]string{launch.IdentityChallengeHeader: challenge})
	body := decodeJSON(t, readBody(resp))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("identity challenge = %d", resp.StatusCode)
	}
	proofAny, _ := body["proof"].(string)
	if proofAny == "" || proofAny == inst.Token || proofAny != launch.RuntimeIdentityProof(inst.Token, challenge, identity) {
		t.Fatalf("invalid identity proof response: %+v", body)
	}

	// Shutdown requires both a fresh challenge and valid HMAC proof.
	bad := requestApp(t, app, cookieJar{}, http.MethodPost, launch.RuntimeShutdownPath, "", map[string]string{launch.IdentityChallengeHeader: challenge, launch.ShutdownProofHeader: "bad"})
	if bad.StatusCode != http.StatusNotFound || shutdownCalls.Load() != 0 {
		t.Fatalf("invalid shutdown proof = %d calls=%d", bad.StatusCode, shutdownCalls.Load())
	}
	valid := requestApp(t, app, cookieJar{}, http.MethodPost, launch.RuntimeShutdownPath, "", map[string]string{
		launch.IdentityChallengeHeader: challenge,
		launch.ShutdownProofHeader:     launch.RuntimeShutdownProof(inst.Token, challenge, inst.InstanceID),
	})
	if valid.StatusCode != http.StatusAccepted {
		t.Fatalf("valid shutdown = %d", valid.StatusCode)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && shutdownCalls.Load() == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	if shutdownCalls.Load() != 1 {
		t.Fatalf("shutdown callback calls = %d, want 1", shutdownCalls.Load())
	}
}
