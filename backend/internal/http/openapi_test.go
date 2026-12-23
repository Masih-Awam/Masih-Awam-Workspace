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

func TestProjectRevisionAndValidationOpenAPI(t *testing.T) {
	paths := openapiPathsCore()
	collection := paths["/api/v1/projects"].(oaMap)
	create := collection["post"].(oaMap)
	if _, ok := create["responses"].(oaMap)["422"]; !ok {
		t.Fatal("project creation must document hard validation errors as 422")
	}
	if _, ok := create["responses"].(oaMap)["201"].(oaMap)["headers"].(oaMap)["ETag"]; !ok {
		t.Fatal("project creation must document its ETag response header")
	}

	project := paths["/api/v1/projects/{project}"].(oaMap)
	get := project["get"].(oaMap)
	if _, ok := get["responses"].(oaMap)["200"].(oaMap)["headers"].(oaMap)["ETag"]; !ok {
		t.Fatal("project retrieval must document its ETag response header")
	}
	put := project["put"].(oaMap)
	foundIfMatch := false
	for _, raw := range put["parameters"].([]oaMap) {
		if raw["in"] == "header" && raw["name"] == "If-Match" && raw["required"] == false {
			foundIfMatch = true
		}
	}
	if !foundIfMatch {
		t.Fatal("project save must document optional If-Match header")
	}
	responses := put["responses"].(oaMap)
	for _, status := range []string{"200", "400", "409", "422"} {
		if _, ok := responses[status]; !ok {
			t.Fatalf("project save must document %s response", status)
		}
	}
	if _, ok := responses["200"].(oaMap)["headers"].(oaMap)["ETag"]; !ok {
		t.Fatal("project save must document its ETag response header")
	}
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
		OpenAPI    string                               `json:"openapi"`
		Servers    []map[string]any                     `json:"servers"`
		Tags       []struct{ Name, Description string } `json:"tags"`
		Components struct {
			Schemas         map[string]any `json:"schemas"`
			SecuritySchemes map[string]any `json:"securitySchemes"`
		} `json:"components"`
		Paths map[string]map[string]struct {
			Summary     string                                   `json:"summary"`
			Tags        []string                                 `json:"tags"`
			Security    []map[string]any                         `json:"security"`
			Parameters  []struct{ Name, In, Description string } `json:"parameters"`
			RequestBody *struct {
				Content map[string]map[string]any `json:"content"`
			} `json:"requestBody"`
			Responses map[string]struct {
				Description string                    `json:"description"`
				Headers     map[string]any            `json:"headers"`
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
		if norm == "/api/v1/runtime/{project}" || norm == "/api/v1/runtime/{project}/{proxyPath}" {
			if _, ok := doc.Paths["/api/v1/runtime/{project}/{proxyPath}"]["get"]; !ok {
				t.Fatal("runtime proxy route missing from OpenAPI paths")
			}
			continue
		}
		methods, ok := doc.Paths[norm]
		if !ok {
			t.Fatalf("Fiber route %s %s (%s) missing from OpenAPI paths", r.Method, r.Path, norm)
		}
		if _, ok := methods[m]; !ok {
			t.Fatalf("Fiber route %s %s missing method %s in OpenAPI paths", r.Method, norm, m)
		}
	}

	// 4. Operation completeness & /api/v1 enforcement
	definedTags := make(map[string]string, len(doc.Tags))
	for _, tg := range doc.Tags {
		definedTags[tg.Name] = tg.Description
	}
	noBody := map[string]bool{
		"POST /api/v1/logout":                                             true,
		"POST /api/v1/connectors/{engine}/install":                        true,
		"POST /api/v1/connectors/{engine}/skip":                           true,
		"POST /api/v1/toolchains/{stack}/install":                         true,
		"POST /api/v1/projects/{project}/publish":                         true,
		"POST /api/v1/projects/{project}/migrations/{migration}/rollback": true,
		"POST /api/v1/projects/{project}/runtime/start":                   true,
		"POST /api/v1/projects/{project}/runtime/stop":                    true,
		"POST /api/v1/ai/disconnect":                                      true,
		"POST /api/v1/ai/conversations/{id}/stop":                         true,
		"POST /api/v1/ai/conversations/{id}/spec/approve":                 true,
		"POST /oidc/userinfo":                                             true,
	}

	for pathStr, methods := range doc.Paths {
		if strings.HasPrefix(pathStr, "/api/") && !strings.HasPrefix(pathStr, "/api/v1/") {
			t.Fatalf("unversioned /api path in OpenAPI: %s", pathStr)
		}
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
			if (method == "post" || method == "put" || method == "patch") && !strings.HasPrefix(pathStr, "/api/v1/runtime/") && !noBody[key] {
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
			if len(op.Security) > 0 {
				for _, code := range []string{"401", "500"} {
					if _, ok := op.Responses[code].Content["application/problem+json"]; !ok {
						t.Fatalf("%s: protected route missing RFC 9457 %s response", key, code)
					}
				}
			}
			isMutating := method == "post" || method == "put" || method == "patch" || method == "delete"
			if strings.HasPrefix(pathStr, "/api/") && isMutating && !strings.HasPrefix(pathStr, "/api/v1/runtime/") {
				for _, code := range []string{"403", "413", "415", "500"} {
					if _, ok := op.Responses[code].Content["application/problem+json"]; !ok {
						t.Fatalf("%s: mutating /api route missing RFC 9457 %s response", key, code)
					}
				}
			}
			for _, code := range []string{"429", "503"} {
				if r, ok := op.Responses[code]; ok {
					if _, isProb := r.Content["application/problem+json"]; isProb {
						if _, hasRetry := r.Headers["Retry-After"]; !hasRetry {
							t.Fatalf("%s -> %s: missing Retry-After header", key, code)
						}
					}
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

func TestWorkspaceAPI4xx5xxUseRFC9457(t *testing.T) {
	db, err := store.Open("sqlite", t.TempDir()+"/rfc9457.db")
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
	app := New(svc, Options{Projects: repo})

	checkProblem := func(method, target, body string, wantStatus int) {
		t.Helper()
		var r io.Reader
		if body != "" {
			r = strings.NewReader(body)
		}
		req := httptest.NewRequest(method, target, r)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := app.Test(req, -1)
		if err != nil {
			t.Fatalf("%s %s failed: %v", method, target, err)
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != wantStatus {
			t.Fatalf("%s %s status = %d, want %d", method, target, resp.StatusCode, wantStatus)
		}
		if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "application/problem+json") {
			t.Fatalf("%s %s Content-Type = %q, want application/problem+json", method, target, ct)
		}
		raw, _ := io.ReadAll(resp.Body)
		var p ProblemDetails
		if err := json.Unmarshal(raw, &p); err != nil {
			t.Fatalf("%s %s invalid problem json: %v (%s)", method, target, err, string(raw))
		}
		if p.Type == "" || p.Title == "" || p.Status != wantStatus || p.Detail == "" || p.Code == "" || p.Error == "" || p.TraceID == "" || p.RequestID == "" || p.Timestamp == "" {
			t.Fatalf("%s %s incomplete RFC 9457 fields: %+v", method, target, p)
		}
	}

	checkProblem(http.MethodGet, "/api/v1/me", "", http.StatusUnauthorized)
	checkProblem(http.MethodPost, "/api/v1/login", `{"email":"nobody@example.com","password":"wrong"}`, http.StatusUnauthorized)
	checkProblem(http.MethodGet, "/api/v1/projects/bad!id", "", http.StatusUnauthorized)
	checkProblem(http.MethodPost, "/api/v1/crypto", `{bad`, http.StatusUnauthorized)
}
