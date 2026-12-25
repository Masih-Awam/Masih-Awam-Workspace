package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandbox"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/security"
)

func TestCryptoOperationsEndpoint(t *testing.T) {
	e := newEnv(t, httpapi.Options{})
	// Unauthenticated blocked
	if code, _ := e.post("/api/v1/crypto", `{"operation":"generateToken"}`, nil); code != 401 {
		t.Fatalf("unauthed crypto: %d", code)
	}
	e.signedIn()

	// Invalid JSON & unknown op
	if code, _ := e.post("/api/v1/crypto", `{bad`, nil); code != 400 {
		t.Fatalf("invalid json: %d", code)
	}
	if code, _ := e.post("/api/v1/crypto", `{"operation":"nope"}`, nil); code != 400 {
		t.Fatalf("unknown op: %d", code)
	}

	// hashPassword
	if code, _ := e.post("/api/v1/crypto", `{"operation":"hashPassword"}`, nil); code != 400 {
		t.Fatalf("empty password: %d", code)
	}
	tooLong := strings.Repeat("a", 2000)
	if code, _ := e.post("/api/v1/crypto", `{"operation":"hashPassword","input":"`+tooLong+`"}`, nil); code != 400 {
		t.Fatalf("too long password: %d", code)
	}
	code, res := e.post("/api/v1/crypto", `{"operation":"hashPassword","input":"hunter2!"}`, nil)
	if code != 200 || res["ok"] != true {
		t.Fatalf("hashPassword default: %d %v", code, res)
	}
	argonHash, _ := res["hash"].(string)

	code, res = e.post("/api/v1/crypto", `{"operation":"hashPassword","algorithm":"bcrypt","input":"hunter2!"}`, nil)
	if code != 200 || res["ok"] != true {
		t.Fatalf("hashPassword bcrypt: %d %v", code, res)
	}
	bcryptHash, _ := res["hash"].(string)

	// verifyPassword
	if code, _ := e.post("/api/v1/crypto", `{"operation":"verifyPassword","input":"`+tooLong+`"}`, nil); code != 400 {
		t.Fatalf("verify too long: %d", code)
	}
	if code, res := e.post("/api/v1/crypto", `{"operation":"verifyPassword","hash":`+mustJSON(t, argonHash)+`,"input":"hunter2!"}`, nil); code != 200 || res["valid"] != true {
		t.Fatalf("verify argon match: %d %v", code, res)
	}
	if code, res := e.post("/api/v1/crypto", `{"operation":"verifyPassword","hash":`+mustJSON(t, bcryptHash)+`,"input":"wrong"}`, nil); code != 200 || res["valid"] != false {
		t.Fatalf("verify bcrypt mismatch: %d %v", code, res)
	}

	// generateToken (default, min clamp, max clamp)
	for _, b := range []int{0, 4, 256} {
		code, res := e.post("/api/v1/crypto", mustJSON(t, map[string]any{"operation": "generateToken", "bytes": b}), nil)
		if code != 200 || res["token"] == "" {
			t.Fatalf("generateToken(%d): %d %v", b, code, res)
		}
	}

	// hashToken
	if code, _ := e.post("/api/v1/crypto", `{"operation":"hashToken"}`, nil); code != 400 {
		t.Fatalf("hashToken empty: %d", code)
	}
	hugeTok := strings.Repeat("x", 65*1024)
	if code, _ := e.post("/api/v1/crypto", mustJSON(t, map[string]any{"operation": "hashToken", "input": hugeTok}), nil); code != 413 && code != 400 {
		t.Fatalf("hashToken huge: %d", code)
	}
	if code, res := e.post("/api/v1/crypto", `{"operation":"hashToken","input":"tok-123"}`, nil); code != 200 || res["hash"] != security.HashToken("tok-123") {
		t.Fatalf("hashToken ok: %d %v", code, res)
	}

	// signJwt & verifyJwt
	if code, _ := e.post("/api/v1/crypto", `{"operation":"signJwt"}`, nil); code != 400 {
		t.Fatalf("signJwt empty secret: %d", code)
	}
	code, res = e.post("/api/v1/crypto", `{"operation":"signJwt","secret":"s3cr3t","expiresIn":60,"payload":{"sub":"u1"}}`, nil)
	if code != 200 || res["token"] == "" {
		t.Fatalf("signJwt: %d %v", code, res)
	}
	jwtTok, _ := res["token"].(string)

	if code, _ := e.post("/api/v1/crypto", `{"operation":"verifyJwt"}`, nil); code != 400 {
		t.Fatalf("verifyJwt empty secret: %d", code)
	}
	if code, _ := e.post("/api/v1/crypto", mustJSON(t, map[string]any{"operation": "verifyJwt", "secret": "s", "input": hugeTok}), nil); code != 413 && code != 400 {
		t.Fatalf("verifyJwt huge: %d", code)
	}
	if code, res := e.post("/api/v1/crypto", mustJSON(t, map[string]any{"operation": "verifyJwt", "secret": "s3cr3t", "input": jwtTok}), nil); code != 200 || res["valid"] != true {
		t.Fatalf("verifyJwt ok: %d %v", code, res)
	}
}

func TestCodegenToolchainsArchiveAndTestRunnerEndpoints(t *testing.T) {
	projectsDir := t.TempDir()
	fake := &fakeSandbox{items: nil}
	e := newEnv(t, httpapi.Options{Sandbox: fake, ProjectsDir: projectsDir})
	e.signedIn()

	// Toolchains list & install
	resp := e.do("GET", "/api/v1/toolchains", nil, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("GET toolchains: %d", resp.StatusCode)
	}
	if code, res := e.post("/api/v1/toolchains/nodejs/install", "{}", nil); code != 200 || res["stack"] != "nodejs" {
		t.Fatalf("install toolchain: %d %v", code, res)
	}
	fake.err = sandbox.ErrNotConfigured
	if code, _ := e.post("/api/v1/toolchains/nodejs/install", "{}", nil); code == 200 {
		t.Fatalf("expected error when sandbox err set, got %d", code)
	}
	fake.err = nil

	// Artifact not found paths
	if resp := e.do("GET", "/api/v1/projects/bad!id/codegen/latest", nil, nil); resp.StatusCode != 400 {
		t.Fatalf("getLatestCodegen invalid id: %d", resp.StatusCode)
	}
	if resp := e.do("GET", "/api/v1/projects/missing/codegen/latest", nil, nil); resp.StatusCode != 404 {
		t.Fatalf("getLatestCodegen missing: %d", resp.StatusCode)
	}
	if resp := e.do("GET", "/api/v1/projects/bad!id/codegen/download", nil, nil); resp.StatusCode != 400 {
		t.Fatalf("downloadCodegen invalid id: %d", resp.StatusCode)
	}
	if resp := e.do("GET", "/api/v1/projects/missing/codegen/download", nil, nil); resp.StatusCode != 404 {
		t.Fatalf("downloadCodegen missing: %d", resp.StatusCode)
	}
	if code, _ := e.post("/api/v1/projects/bad!id/tests/run", "{}", nil); code != 400 {
		t.Fatalf("runGeneratedTests bad id: %d", code)
	}
	if code, _ := e.post("/api/v1/projects/missing/tests/run", "{}", nil); code != 409 {
		t.Fatalf("runGeneratedTests missing: %d", code)
	}

	// Create a React frontend project + run codegen to populate ProjectsDir artifacts
	reactModel, _ := json.Marshal(map[string]any{
		"id": "p-react-1", "name": "Storefront", "description": "Desc", "kind": "frontend", "stackId": "react", "frameworkId": "vite", "colorId": "amber", "updatedAt": 1000,
		"elements": []any{
			map[string]any{"id": "ent-item", "kind": "entity", "name": "Item", "attributes": []any{map[string]any{"id": "a-id", "name": "id", "dataType": "uuid", "primaryKey": true}}},
			map[string]any{"id": "act-init", "kind": "clientAction", "name": "Init", "nodes": []any{map[string]any{"id": "n-1", "type": "start", "name": "Start"}, map[string]any{"id": "n-msg", "type": "feedbackMessage", "name": "Msg", "props": map[string]any{"message": `"Ready"`, "severity": "info"}}, map[string]any{"id": "n-2", "type": "end", "name": "End"}}, "edges": []any{map[string]any{"id": "e-1", "from": "n-1", "port": "out", "to": "n-msg"}, map[string]any{"id": "e-2", "from": "n-msg", "port": "out", "to": "n-2"}}},
			map[string]any{"id": "scr-home", "kind": "screen", "name": "Home", "route": "/", "widgets": []any{map[string]any{"id": "w-1", "type": "text", "name": "Title", "props": map[string]any{"text": `"Hi"`}}}},
			map[string]any{"id": "su-home", "kind": "testSuite", "name": "Home", "layer": "interface", "targetId": "scr-home", "cases": []any{map[string]any{"id": "c-1", "name": "renders", "steps": []any{map[string]any{"action": "expectText", "target": "Hi"}}}}},
			map[string]any{"id": "su-act", "kind": "testSuite", "name": "Init", "layer": "logic", "targetId": "act-init", "cases": []any{map[string]any{"id": "c-2", "name": "runs", "assertions": []any{map[string]any{"kind": "feedbackContains", "target": "message", "expected": "Ready"}}}}},
		},
	})
	if code, _ := e.post("/api/v1/projects", string(reactModel), nil); code != 201 && code != 200 {
		t.Fatalf("create react project: %d", code)
	}
	if code, res := e.post("/api/v1/projects/p-react-1/codegen", "{}", nil); code != 200 || res["ok"] != true {
		t.Fatalf("react codegen: %d %v", code, res)
	}

	// Fetch latest artifact & download zip
	if resp := e.do("GET", "/api/v1/projects/p-react-1/codegen/latest", nil, nil); resp.StatusCode != 200 {
		t.Fatalf("getLatestCodegen ok: %d", resp.StatusCode)
	}
	dl := e.do("GET", "/api/v1/projects/p-react-1/codegen/download", nil, nil)
	dlBytes, _ := io.ReadAll(dl.Body)
	if dl.StatusCode != 200 || !bytes.HasPrefix(dlBytes, []byte("PK")) {
		t.Fatalf("downloadCodegen zip: %d len=%d", dl.StatusCode, len(dlBytes))
	}

	// Write a non-UTF8 asset into source/ to exercise base64 encoding branch in runGeneratedTests
	binPath := filepath.Join(projectsDir, "p-react-1", "published", "source", "bin.dat")
	_ = os.WriteFile(binPath, []byte{0xff, 0xfe, 0x00}, 0o600)

	// Run generated tests with suiteIds & caseId
	if code, res := e.post("/api/v1/projects/p-react-1/tests/run", `{"suiteIds":["s1.*"],"caseId":"c[1]"}`, nil); code != 200 || res["ok"] != true {
		t.Fatalf("runGeneratedTests caseId: %d %v", code, res)
	}
	if code, res := e.post("/api/v1/projects/p-react-1/tests/run", `{"suiteIds":["s1+2",""]}`, nil); code != 200 || res["ok"] != true {
		t.Fatalf("runGeneratedTests suiteIds: %d %v", code, res)
	}

	// Error mappings in runGeneratedTests
	fake.err = sandbox.ErrToolchainNotInstalled
	if code, _ := e.post("/api/v1/projects/p-react-1/tests/run", "{}", nil); code != 409 {
		t.Fatalf("runGeneratedTests not installed: %d", code)
	}
	fake.err = sandbox.ErrNotConfigured
	if code, _ := e.post("/api/v1/projects/p-react-1/tests/run", "{}", nil); code != 503 {
		t.Fatalf("runGeneratedTests not configured: %d", code)
	}
	fake.err = errors.New("boom")
	if code, _ := e.post("/api/v1/projects/p-react-1/tests/run", "{}", nil); code == 200 {
		t.Fatalf("runGeneratedTests generic error: %d", code)
	}
}

type runtimeProxyFakeSandbox struct {
	fakeSandbox
	proxyResp *http.Response
	proxyErr  error
}

func (r *runtimeProxyFakeSandbox) ProxyRuntime(_ context.Context, _, _, _, _ string, _ http.Header, _ []byte) (*http.Response, error) {
	if r.proxyErr != nil {
		return nil, r.proxyErr
	}
	return r.proxyResp, nil
}

func TestRuntimeHTTPHandlers(t *testing.T) {
	projectsDir := t.TempDir()
	rfs := &runtimeProxyFakeSandbox{
		fakeSandbox: fakeSandbox{
			items: []projectdb.Item{{Engine: "postgres", Name: "PostgreSQL", Bundled: "1.0.0"}},
		},
	}
	e := newEnv(t, httpapi.Options{Sandbox: rfs, ProjectsDir: projectsDir})
	e.signedIn()

	// Invalid project ids
	if code, _ := e.post("/api/v1/projects/bad!id/runtime/start", "{}", nil); code != 400 {
		t.Fatalf("startRuntime bad id: %d", code)
	}
	if code, _ := e.post("/api/v1/projects/bad!id/runtime/stop", "{}", nil); code != 400 {
		t.Fatalf("stopRuntime bad id: %d", code)
	}
	if resp := e.do("GET", "/api/v1/projects/bad!id/runtime/status", nil, nil); resp.StatusCode != 400 {
		t.Fatalf("getRuntimeStatus bad id: %d", resp.StatusCode)
	}
	if resp := e.do("GET", "/api/v1/runtime/bad!id/health", nil, nil); resp.StatusCode != 400 {
		t.Fatalf("proxyRuntime bad id: %d", resp.StatusCode)
	}

	// Missing project & missing published artifact
	if code, _ := e.post("/api/v1/projects/missing/runtime/start", "{}", nil); code != 404 {
		t.Fatalf("startRuntime missing project: %d", code)
	}
	projBody := sampleProjectJSON("p-rt-1", "RuntimeAPI", "backend", "nodejs", "express", "")
	if code, _ := e.post("/api/v1/projects", projBody, nil); code != 201 && code != 200 {
		t.Fatalf("create project: %d", code)
	}
	if code, _ := e.post("/api/v1/projects/p-rt-1/runtime/start", "{}", nil); code != 400 {
		t.Fatalf("startRuntime unpublished: %d", code)
	}

	// Publish & start runtime
	if code, _ := e.post("/api/v1/projects/p-rt-1/codegen", "{}", nil); code != 200 {
		t.Fatalf("codegen: %d", code)
	}
	code, res := e.post("/api/v1/projects/p-rt-1/runtime/start", "{}", nil)
	if code != 200 || res["running"] != true || res["proxyUrl"] != "/api/v1/runtime/p-rt-1" {
		t.Fatalf("startRuntime ok: %d %v", code, res)
	}

	// Status, list statuses, stop
	if resp := e.do("GET", "/api/v1/projects/p-rt-1/runtime/status", nil, nil); resp.StatusCode != 200 {
		t.Fatalf("getRuntimeStatus: %d", resp.StatusCode)
	}
	if resp := e.do("GET", "/api/v1/runtimes", nil, nil); resp.StatusCode != 200 {
		t.Fatalf("listRuntimeStatuses: %d", resp.StatusCode)
	}
	if code, _ := e.post("/api/v1/projects/p-rt-1/runtime/stop", "{}", nil); code != 200 {
		t.Fatalf("stopRuntime: %d", code)
	}

	// ProxyRuntime success & error paths
	rfs.proxyResp = &http.Response{
		StatusCode: http.StatusCreated,
		Header:     http.Header{"X-Upstream": {"1"}, "Set-Cookie": {"sid=abc; Path=/"}},
		Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
	}
	resp := e.do("GET", "/api/v1/runtime/p-rt-1/items?a=1", nil, nil)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("proxyRuntime: %d", resp.StatusCode)
	}
	rfs.proxyErr = sandbox.ErrNotConfigured
	respErr := e.do("GET", "/api/v1/runtime/p-rt-1/items", nil, nil)
	if respErr.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("proxyRuntime err: %d", respErr.StatusCode)
	}

	// Start/Stop/Status error propagation
	rfs.err = sandbox.ErrNotConfigured
	if code, _ := e.post("/api/v1/projects/p-rt-1/runtime/start", "{}", nil); code != 503 {
		t.Fatalf("startRuntime err: %d", code)
	}
	if code, _ := e.post("/api/v1/projects/p-rt-1/runtime/stop", "{}", nil); code != 503 {
		t.Fatalf("stopRuntime err: %d", code)
	}
	if resp := e.do("GET", "/api/v1/projects/p-rt-1/runtime/status", nil, nil); resp.StatusCode != 503 {
		t.Fatalf("getRuntimeStatus err: %d", resp.StatusCode)
	}
	if resp := e.do("GET", "/api/v1/runtimes", nil, nil); resp.StatusCode != 503 {
		t.Fatalf("listRuntimeStatuses err: %d", resp.StatusCode)
	}
}

func TestMountSPAAndDiskServing(t *testing.T) {
	webDir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(webDir, "assets"), 0o755)
	_ = os.WriteFile(filepath.Join(webDir, "index.html"), []byte("<!doctype html><html><body>SPA</body></html>"), 0o644)
	_ = os.WriteFile(filepath.Join(webDir, "assets", "app.js"), []byte("console.log(1)"), 0o644)

	eDisk := newEnv(t, httpapi.Options{WebDir: webDir})
	if r := eDisk.do("GET", "/assets/app.js", nil, nil); r.StatusCode != 200 || !strings.Contains(r.Header.Get("Cache-Control"), "immutable") {
		t.Fatalf("disk asset: %d %q", r.StatusCode, r.Header.Get("Cache-Control"))
	}
	if r := eDisk.do("GET", "/projects/123", nil, nil); r.StatusCode != 200 || r.Header.Get("Cache-Control") != "no-cache" {
		t.Fatalf("disk fallback route: %d %q", r.StatusCode, r.Header.Get("Cache-Control"))
	}
	if r := eDisk.do("GET", "/assets/missing.js", nil, nil); r.StatusCode != 404 {
		t.Fatalf("disk missing ext: %d", r.StatusCode)
	}

	memFS := fstest.MapFS{
		"index.html":    &fstest.MapFile{Data: []byte("<html>embedded</html>")},
		"assets/app.js": &fstest.MapFile{Data: []byte("console.log(2)")},
	}
	eFS := newEnv(t, httpapi.Options{WebFS: memFS})
	if r := eFS.do("GET", "/", nil, nil); r.StatusCode != 200 {
		t.Fatalf("fs root: %d", r.StatusCode)
	}
	if r := eFS.do("GET", "/assets/app.js", nil, nil); r.StatusCode != 200 || !strings.Contains(r.Header.Get("Cache-Control"), "immutable") {
		t.Fatalf("fs asset: %d", r.StatusCode)
	}
	if r := eFS.do("GET", "/projects/abc", nil, nil); r.StatusCode != 200 {
		t.Fatalf("fs client route: %d", r.StatusCode)
	}
	if r := eFS.do("GET", "/assets/missing.js", nil, nil); r.StatusCode != 404 {
		t.Fatalf("fs missing asset: %d", r.StatusCode)
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
