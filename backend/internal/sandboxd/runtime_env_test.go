package sandboxd

import (
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func TestResolveReactPublicEnvFiltersSecretsAndPrivateEnv(t *testing.T) {
	req := toolchain.RuntimeStartRequest{
		Stack: "react",
		Env: map[string]string{
			"INTERNAL_HOST": "10.0.0.5",
			"JWT_SECRET":    "synthetic-secret",
		},
		PublicEnv: map[string]string{
			"PUBLIC_APP_NAME": "MasihAwam",
			"API_SECRET":      "should-also-be-blocked",
		},
	}

	got := resolveReactPublicEnv(req)
	if got["PUBLIC_APP_NAME"] != "MasihAwam" {
		t.Fatalf("expected PUBLIC_APP_NAME in react public env, got %+v", got)
	}
	for _, forbidden := range []string{"INTERNAL_HOST", "JWT_SECRET", "API_SECRET"} {
		if _, ok := got[forbidden]; ok {
			t.Fatalf("did not expect %q in react public env, got %+v", forbidden, got)
		}
	}

	legacyReq := toolchain.RuntimeStartRequest{
		Stack: "react",
		Env: map[string]string{
			"HR_BACKEND_URL": "/api/runtime/hr",
			"AUTH_TOKEN":     "synthetic-token",
		},
	}
	legacyGot := resolveReactPublicEnv(legacyReq)
	if legacyGot["HR_BACKEND_URL"] != "/api/runtime/hr" {
		t.Fatalf("expected legacy HR_BACKEND_URL in react public env, got %+v", legacyGot)
	}
	if _, ok := legacyGot["AUTH_TOKEN"]; ok {
		t.Fatalf("expected AUTH_TOKEN to be filtered from legacy react env")
	}
}
