package httpapi_test

import (
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandbox"
)

func TestCodegenUnverifiedWhenSandboxNotConfigured(t *testing.T) {
	e, fake := newSandboxEnv(t)
	e.signedIn()

	projBody := sampleProjectJSON("p-cg-1", "Backend API", "backend", "nodejs", "express", "")
	if code, _ := e.post("/api/projects", projBody, nil); code != 201 && code != 200 {
		t.Fatalf("create project status = %d", code)
	}

	fake.err = sandbox.ErrNotConfigured
	code, res := e.post("/api/projects/p-cg-1/codegen", "{}", nil)
	if code != 200 {
		t.Fatalf("codegen status = %d, res = %v", code, res)
	}
	if ok, _ := res["ok"].(bool); ok {
		t.Fatalf("expected ok=false when sandbox not configured, got %v", res)
	}
	if gen, _ := res["generated"].(bool); !gen {
		t.Fatalf("expected generated=true, got %v", res)
	}
	if ver, _ := res["verified"].(bool); ver {
		t.Fatalf("expected verified=false, got %v", res)
	}
	if status, _ := res["verificationStatus"].(string); status != "unverified" {
		t.Fatalf("expected verificationStatus='unverified', got %q", status)
	}
}

func TestCodegenVerifiedWhenSandboxPasses(t *testing.T) {
	e, _ := newSandboxEnv(t)
	e.signedIn()

	projBody := sampleProjectJSON("p-cg-2", "Backend API", "backend", "nodejs", "express", "")
	if code, _ := e.post("/api/projects", projBody, nil); code != 201 && code != 200 {
		t.Fatalf("create project status = %d", code)
	}

	code, res := e.post("/api/projects/p-cg-2/codegen", "{}", nil)
	if code != 200 {
		t.Fatalf("codegen status = %d, res = %v", code, res)
	}
	if ok, _ := res["ok"].(bool); !ok {
		t.Fatalf("expected ok=true when sandbox passes, got %v", res)
	}
	if ver, _ := res["verified"].(bool); !ver {
		t.Fatalf("expected verified=true, got %v", res)
	}
	if status, _ := res["verificationStatus"].(string); status != "verified" {
		t.Fatalf("expected verificationStatus='verified', got %q", status)
	}
}
