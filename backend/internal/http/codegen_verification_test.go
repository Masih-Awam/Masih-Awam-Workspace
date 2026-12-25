package httpapi_test

import (
	"encoding/json"
	"testing"

	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandbox"
)

func TestCodegenUnverifiedWhenSandboxNotConfigured(t *testing.T) {
	e, fake := newSandboxEnv(t)
	e.signedIn()

	projBody := sampleProjectJSON("p-cg-1", "Backend API", "backend", "nodejs", "express", "")
	if code, _ := e.post("/api/v1/projects", projBody, nil); code != 201 && code != 200 {
		t.Fatalf("create project status = %d", code)
	}

	fake.err = sandbox.ErrNotConfigured
	code, res := e.post("/api/v1/projects/p-cg-1/codegen", "{}", nil)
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
	if code, _ := e.post("/api/v1/projects", projBody, nil); code != 201 && code != 200 {
		t.Fatalf("create project status = %d", code)
	}

	code, res := e.post("/api/v1/projects/p-cg-2/codegen", "{}", nil)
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

func TestCodegenEmitsServerVerifiedReceiptFromActualSandboxVerification(t *testing.T) {
	fake := &fakeSandbox{}
	e := newEnv(t, httpapi.Options{Sandbox: fake})
	e.signedIn()

	projBody := sampleProjectJSON("p-cg-rcpt", "StockApp", "backend", "nodejs", "express", "")
	if code, _ := e.post("/api/v1/projects", projBody, nil); code != 201 && code != 200 {
		t.Fatalf("create project status = %d", code)
	}

	// 1. Sandbox unconfigured -> server emits blocked receipt with toolchain_available=false
	fake.err = sandbox.ErrNotConfigured
	code, res := e.post("/api/v1/projects/p-cg-rcpt/codegen", `{"requirement_ids":["req-1"]}`, nil)
	if code != 200 {
		t.Fatalf("codegen status = %d, res = %v", code, res)
	}
	rawBlocked, _ := json.Marshal(res["verification_receipt"])
	var blockedReceipt httpapi.VerificationReceipt
	if err := json.Unmarshal(rawBlocked, &blockedReceipt); err != nil {
		t.Fatalf("unmarshal blocked receipt: %v", err)
	}
	if blockedReceipt.Status != "blocked" || blockedReceipt.ToolchainAvailable || blockedReceipt.RequirementResults["req-1"] != "blocked" {
		t.Fatalf("unexpected blocked receipt: %+v", blockedReceipt)
	}

	// 2. Sandbox passes without Playwright step -> server emits passed receipt with browser_verified=false and req-1="unverified" (no per-requirement evidence)
	fake.err = nil
	code, res = e.post("/api/v1/projects/p-cg-rcpt/codegen", `{"requirement_ids":["req-1"]}`, nil)
	if code != 200 {
		t.Fatalf("codegen pass status = %d, res = %v", code, res)
	}
	rawPass, _ := json.Marshal(res["verification_receipt"])
	var passReceipt httpapi.VerificationReceipt
	if err := json.Unmarshal(rawPass, &passReceipt); err != nil {
		t.Fatalf("unmarshal pass receipt: %v", err)
	}
	if passReceipt.Status != "passed" || passReceipt.BrowserVerified || !passReceipt.TestsPassed || passReceipt.RequirementResults["req-1"] != "unverified" {
		t.Fatalf("unexpected passed receipt: %+v", passReceipt)
	}
}
