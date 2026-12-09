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

func TestCodegenUIUXReportsStaticOnlyNotVerified(t *testing.T) {
	e, _ := newSandboxEnv(t)
	e.signedIn()

	projBody := `{"id":"p-uiux-1","name":"Landing","kind":"uiux","stackId":"html","frameworkId":"html","data":"{\"elements\":[{\"id\":\"s1\",\"kind\":\"screen\",\"name\":\"Home\",\"route\":\"/\",\"html\":\"<h1>Hello</h1>\"}]}"}`
	if code, _ := e.post("/api/projects", projBody, nil); code != 201 && code != 200 {
		t.Fatalf("create uiux project status = %d", code)
	}

	code, res := e.post("/api/projects/p-uiux-1/codegen", "{}", nil)
	if code != 200 {
		t.Fatalf("uiux codegen status = %d, res = %v", code, res)
	}
	if ok, _ := res["ok"].(bool); !ok {
		t.Fatalf("expected ok=true for valid static HTML, got %v", res)
	}
	if ver, _ := res["verified"].(bool); ver {
		t.Fatalf("expected verified=false for static-only UI/UX HTML, got true")
	}
	if status, _ := res["verificationStatus"].(string); status != "static_only" {
		t.Fatalf("expected verificationStatus='static_only', got %q", status)
	}
}

func TestCodegenEmitsServerSignedReceiptFromActualSandboxVerification(t *testing.T) {
	const secret = "codegen-receipt-secret-0123456789"
	fake := &fakeSandbox{}
	e := newEnv(t, httpapi.Options{Sandbox: fake, VerificationReceiptSecret: secret})
	e.signedIn()

	projBody := sampleProjectJSON("p-cg-rcpt", "StockApp", "backend", "nodejs", "express", "")
	if code, _ := e.post("/api/projects", projBody, nil); code != 201 && code != 200 {
		t.Fatalf("create project status = %d", code)
	}

	// 1. Sandbox unconfigured -> server signs blocked receipt with toolchain_available=false
	fake.err = sandbox.ErrNotConfigured
	code, res := e.post("/api/projects/p-cg-rcpt/codegen", `{"requirement_ids":["req-1"]}`, nil)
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
	if okSig, err := httpapi.VerifyVerificationReceipt(blockedReceipt, []byte(secret)); err != nil || !okSig {
		t.Fatalf("expected valid HMAC on blocked receipt: ok=%v err=%v", okSig, err)
	}

	// 2. Sandbox passes without Playwright step -> server signs passed receipt with browser_verified=false and req-1="unverified"
	fake.err = nil
	code, res = e.post("/api/projects/p-cg-rcpt/codegen", `{"requirement_ids":["req-1"]}`, nil)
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
	if okSig, err := httpapi.VerifyVerificationReceipt(passReceipt, []byte(secret)); err != nil || !okSig {
		t.Fatalf("expected valid HMAC on passed receipt: ok=%v err=%v", okSig, err)
	}
}
