package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidc"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

var (
	fiberParamRe = regexp.MustCompile(`:([A-Za-z0-9_]+)`)
	oaParamRe    = regexp.MustCompile(`\{([^}]+)\}`)
)

func normalizeFiberPath(p string) string {
	p = strings.ReplaceAll(p, "/*", "/{proxyPath}")
	return fiberParamRe.ReplaceAllString(p, `{$1}`)
}

func TestOpenAPIAndScalarContract(t *testing.T) {
	db, err := store.Open("sqlite", t.TempDir()+"/openapi.db")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	if err := store.Migrate(db); err != nil {
		t.Fatalf("migrate store: %v", err)
	}
	repo := store.NewRepo(db)
	keys, err := oidc.LoadKeys(t.Context(), repo)
	if err != nil {
		t.Fatalf("load keys: %v", err)
	}
	svc := oidc.NewService(repo, keys, oidc.DefaultOptions("http://127.0.0.1:8787"))
	app := New(svc, Options{})

	// 1. GET /openapi.json
	req := httptest.NewRequest(http.MethodGet, "/openapi.json", nil)
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("GET /openapi.json failed: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	if resp.Header.Get("Cache-Control") != "no-store" || resp.Header.Get("traceparent") == "" || resp.Header.Get("X-Request-Id") == "" {
		t.Fatalf("missing cache/trace headers on /openapi.json")
	}

	raw, _ := io.ReadAll(resp.Body)
	var doc struct {
		OpenAPI    string                    `json:"openapi"`
		Servers    []map[string]any          `json:"servers"`
		Tags       []struct{ Name, Description string } `json:"tags"`
		Components struct {
			Schemas         map[string]any `json:"schemas"`
			SecuritySchemes map[string]any `json:"securitySchemes"`
		} `json:"components"`
		Paths map[string]map[string]struct {
			Summary     string         `json:"summary"`
			Tags        []string       `json:"tags"`
			Parameters  []struct{ Name, In, Description string } `json:"parameters"`
			RequestBody *struct {
				Content map[string]map[string]any `json:"content"`
			} `json:"requestBody"`
			Responses map[string]struct {
				Description string                    `json:"description"`
				Content     map[string]map[string]any `json:"content"`
			} `json:"responses"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("invalid openapi json: %v", err)
	}
	if doc.OpenAPI != "3.1.0" {
		t.Fatalf("openapi = %q, want 3.1.0", doc.OpenAPI)
	}
	if len(doc.Servers) == 0 {
		t.Fatal("expected non-empty servers")
	}
	if _, ok := doc.Components.SecuritySchemes["sessionCookie"]; !ok {
		t.Fatal("missing sessionCookie securityScheme")
	}
	if _, ok := doc.Components.SecuritySchemes["bearerAuth"]; !ok {
		t.Fatal("missing bearerAuth securityScheme")
	}
	if _, ok := doc.Components.Schemas["ProblemDetails"]; !ok {
		t.Fatal("missing ProblemDetails schema")
	}
	if _, ok := doc.Components.Schemas["ValidationError"]; !ok {
		t.Fatal("missing ValidationError schema")
	}

	// 2. Zero broken $refs
	var fullDoc any
	_ = json.Unmarshal(raw, &fullDoc)
	var walkRefs func(any)
	walkRefs = func(v any) {
		switch x := v.(type) {
		case []any:
			for _, item := range x {
				walkRefs(item)
			}
		case map[string]any:
			for k, val := range x {
				if k == "$ref" {
					if ref, ok := val.(string); ok {
						name := strings.TrimPrefix(ref, "#/components/schemas/")
						if _, exists := doc.Components.Schemas[name]; !exists {
							t.Fatalf("broken $ref: %s", ref)
						}
					}
				} else {
					walkRefs(val)
				}
			}
		}
	}
	walkRefs(fullDoc)

	// 3. Full Fiber route parity
	for _, r := range app.GetRoutes() {
		m := strings.ToLower(r.Method)
		if m != "get" && m != "post" && m != "put" && m != "patch" && m != "delete" {
			continue
		}
		if r.Path == "/" || r.Path == "/openapi.json" || r.Path == "/docs" {
			continue
		}
		norm := normalizeFiberPath(r.Path)
		methods, ok := doc.Paths[norm]
		if !ok {
			t.Fatalf("Fiber route %s %s (%s) missing from OpenAPI paths", r.Method, r.Path, norm)
		}
		if _, ok := methods[m]; !ok {
			t.Fatalf("Fiber route %s %s missing method %s in OpenAPI paths", r.Method, norm, m)
		}
	}

	// 4. Operation completeness
	definedTags := make(map[string]string, len(doc.Tags))
	for _, tg := range doc.Tags {
		definedTags[tg.Name] = tg.Description
	}
	noBody := map[string]bool{
		"POST /api/logout":                                     true,
		"POST /api/connectors/{engine}/install":                true,
		"POST /api/connectors/{engine}/skip":                   true,
		"POST /api/toolchains/{stack}/install":                 true,
		"POST /api/projects/{project}/publish":                 true,
		"POST /api/projects/{project}/migrations/{migration}/rollback": true,
		"POST /api/projects/{project}/runtime/start":           true,
		"POST /api/projects/{project}/runtime/stop":            true,
		"POST /api/ai/disconnect":                              true,
		"POST /api/ai/conversations/{id}/stop":                 true,
		"POST /api/ai/conversations/{id}/spec/approve":         true,
		"POST /oidc/userinfo":                                  true,
	}

	for pathStr, methods := range doc.Paths {
		for method, op := range methods {
			key := strings.ToUpper(method) + " " + pathStr
			if op.Summary == "" {
				t.Fatalf("%s: missing summary", key)
			}
			if len(op.Tags) == 0 {
				t.Fatalf("%s: missing tags", key)
			}
			for _, tg := range op.Tags {
				if strings.TrimSpace(definedTags[tg]) == "" {
					t.Fatalf("%s: tag %q missing from top-level tags with description", key, tg)
				}
			}
			hasSuccess := false
			for code, resp := range op.Responses {
				if strings.HasPrefix(code, "2") || strings.HasPrefix(code, "3") {
					hasSuccess = true
					if code != "204" && !strings.HasPrefix(code, "3") && len(resp.Content) == 0 {
						t.Fatalf("%s -> %s: missing content schema", key, code)
					}
				}
			}
			if !hasSuccess {
				t.Fatalf("%s: missing 2xx/3xx response", key)
			}
			if (method == "post" || method == "put" || method == "patch") && !strings.HasPrefix(pathStr, "/api/runtime/") && !noBody[key] {
				if op.RequestBody == nil || len(op.RequestBody.Content) == 0 {
					t.Fatalf("%s: missing requestBody", key)
				}
			}
			for _, m := range oaParamRe.FindAllStringSubmatch(pathStr, -1) {
				found := false
				for _, p := range op.Parameters {
					if p.In == "path" && p.Name == m[1] && p.Description != "" {
						found = true
					}
				}
				if !found {
					t.Fatalf("%s: missing path parameter description for %q", key, m[1])
				}
			}
		}
	}

	// 5. GET /docs (Scalar)
	docsResp, err := app.Test(httptest.NewRequest(http.MethodGet, "/docs", nil), -1)
	if err != nil {
		t.Fatalf("GET /docs failed: %v", err)
	}
	defer func() { _ = docsResp.Body.Close() }()
	if docsResp.StatusCode != http.StatusOK {
		t.Fatalf("/docs status = %d, want 200", docsResp.StatusCode)
	}
	if ct := docsResp.Header.Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("/docs Content-Type = %q", ct)
	}
	if csp := docsResp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "https://cdn.jsdelivr.net") {
		t.Fatalf("/docs CSP missing jsDelivr: %q", csp)
	}
	docsBodyBytes, _ := io.ReadAll(docsResp.Body)
	docsBody := string(docsBodyBytes)
	for _, want := range []string{"/openapi.json", "Scalar.createApiReference", "showDeveloperTools: 'never'"} {
		if !strings.Contains(docsBody, want) {
			t.Fatalf("/docs HTML missing %q", want)
		}
	}
}
