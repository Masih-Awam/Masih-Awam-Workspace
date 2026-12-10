package httpapi_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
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

func TestCodegenUIUXReportsStaticOnlyNotVerified(t *testing.T) {
	e, _ := newSandboxEnv(t)
	e.signedIn()

	projBody := `{"id":"p-uiux-1","name":"Landing","kind":"uiux","stackId":"html","frameworkId":"html","data":"{\"elements\":[{\"id\":\"s1\",\"kind\":\"screen\",\"name\":\"Home\",\"route\":\"/\",\"html\":\"<h1>Hello</h1>\"}]}"}`
	if code, _ := e.post("/api/v1/projects", projBody, nil); code != 201 && code != 200 {
		t.Fatalf("create uiux project status = %d", code)
	}

	code, res := e.post("/api/v1/projects/p-uiux-1/codegen", "{}", nil)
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

	// 2. Sandbox passes without Playwright step -> server emits passed receipt with browser_verified=false and req-1="skipped"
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
	if passReceipt.Status != "passed" || passReceipt.BrowserVerified || !passReceipt.TestsPassed || passReceipt.RequirementResults["req-1"] != "skipped" {
		t.Fatalf("unexpected passed receipt: %+v", passReceipt)
	}
}

func TestRenderVideo5xxDoesNotLeakInternalError(t *testing.T) {
	var logBuf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logBuf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	e, fake := newSandboxEnv(t)
	e.signedIn()

	projBody := `{"id":"p-vid-1","name":"UIUX App","description":"Desc","kind":"uiux","stackId":"html","frameworkId":"tailwind","colorId":"amber","updatedAt":1000,"elements":[{"id":"home","kind":"screen","name":"Home","route":"/","html":"<html><body>Hello</body></html>"}]}`
	if code, _ := e.post("/api/v1/projects", projBody, nil); code != 201 && code != 200 {
		t.Fatalf("create project status = %d", code)
	}

	fake.err = errors.New("dial tcp 10.0.0.5:9000: secret internal host")
	code, res := e.post("/api/v1/projects/p-vid-1/screens/home/render-video", `{"format":"mp4","width":1280,"height":720,"fps":30,"durationS":3,"html":"<html></html>"}`, nil)
	if code != 502 {
		t.Fatalf("render-video status = %d, want 502 (res=%v)", code, res)
	}
	raw, _ := json.Marshal(res)
	body := string(raw)
	if strings.Contains(body, "10.0.0.5") || strings.Contains(body, "secret internal host") {
		t.Fatalf("502 response leaked internal error: %s", body)
	}
	if res["code"] != "video_render_failed" || res["traceId"] == "" || res["requestId"] == "" {
		t.Fatalf("expected RFC 9457 ProblemDetails with traceId/requestId, got %v", res)
	}
	logged := logBuf.String()
	for _, want := range []string{"10.0.0.5", "secret internal host", `"trace_id":`} {
		if !strings.Contains(logged, want) {
			t.Fatalf("expected slog output to contain %q, got: %s", want, logged)
		}
	}
}
