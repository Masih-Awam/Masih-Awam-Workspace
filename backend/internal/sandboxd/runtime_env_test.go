package sandboxd

import (
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func TestResolveReactPublicEnvUsesSingleExplicitPublicContract(t *testing.T) {
	req := toolchain.RuntimeStartRequest{
		Stack: "react",
		Env: map[string]string{
			"INTERNAL_HOST":         "10.0.0.5",
			"OPAQUE_PRIVATE_CANARY": "CANARY_PRIV_9182",
			"JWT_SECRET":            "synthetic-secret",
		},
		PublicEnv: map[string]string{
			"PUBLIC_APP_NAME": "MasihAwam",
			"HR_BACKEND_URL":  "/api/v1/runtime/hr-be",
		},
	}

	got := resolveReactPublicEnv(req)
	if len(got) != 2 || got["PUBLIC_APP_NAME"] != "MasihAwam" || got["HR_BACKEND_URL"] != "/api/v1/runtime/hr-be" {
		t.Fatalf("expected exact PublicEnv entries in react public env, got %+v", got)
	}
	for _, forbidden := range []string{"INTERNAL_HOST", "OPAQUE_PRIVATE_CANARY", "JWT_SECRET"} {
		if _, ok := got[forbidden]; ok {
			t.Fatalf("did not expect %q in react public env, got %+v", forbidden, got)
		}
	}

	// Absent PublicEnv (nil) with populated Env must fail closed (never infer public from Env).
	absentReq := toolchain.RuntimeStartRequest{
		Stack: "react",
		Env: map[string]string{
			"HR_BACKEND_URL":        "/api/v1/runtime/hr",
			"OPAQUE_PRIVATE_CANARY": "CANARY_ABSENT_4412",
		},
	}
	if absentGot := resolveReactPublicEnv(absentReq); len(absentGot) != 0 {
		t.Fatalf("expected absent PublicEnv to return empty map without fallback, got %+v", absentGot)
	}

	// Explicitly empty PublicEnv must also return empty map.
	emptyReq := toolchain.RuntimeStartRequest{
		Stack:     "react",
		Env:       map[string]string{"HR_BACKEND_URL": "/api/v1/runtime/hr"},
		PublicEnv: map[string]string{},
	}
	if emptyGot := resolveReactPublicEnv(emptyReq); len(emptyGot) != 0 {
		t.Fatalf("expected empty PublicEnv to return empty map, got %+v", emptyGot)
	}
}
