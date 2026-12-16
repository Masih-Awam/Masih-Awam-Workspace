package httpapi

import (
	"encoding/json"
	"strconv"
	"strings"
	"sync"

	"github.com/gofiber/fiber/v2"
)

var (
	openapiOnce sync.Once
	openapiJSON []byte
)

const scalarDocsHTML = `<!doctype html>
<html lang="en">
  <head>
    <meta charset="utf-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
    <title>Masih Awam Workspace — API Reference</title>
  </head>
  <body>
    <div id="app"></div>
    <script src="https://cdn.jsdelivr.net/npm/@scalar/api-reference"></script>
    <script>
      Scalar.createApiReference('#app', {
        url: '/openapi.json',
        showDeveloperTools: 'never',
      });
    </script>
  </body>
</html>
`

func (s *server) openapiSpec(c *fiber.Ctx) error {
	openapiOnce.Do(func() {
		raw, err := json.Marshal(buildOpenAPIDocument())
		if err != nil {
			openapiJSON = []byte(`{"openapi":"3.1.0","info":{"title":"Masih Awam Workspace API","version":"0.1.0"},"paths":{}}`)
			return
		}
		openapiJSON = raw
	})
	c.Set(fiber.HeaderContentType, "application/json; charset=utf-8")
	return c.Send(openapiJSON)
}

func (s *server) scalarDocs(c *fiber.Ctx) error {
	c.Set(fiber.HeaderContentType, "text/html; charset=utf-8")
	return c.SendString(scalarDocsHTML)
}

func buildOpenAPIDocument() map[string]any {
	paths := make(map[string]any)
	for k, v := range openapiPathsCore() {
		paths[k] = v
	}
	for k, v := range openapiPathsRuntimeAndAI() {
		paths[k] = v
	}
	applyStandardOpenAPIErrors(paths)
	return map[string]any{
		"openapi": "3.1.0",
		"info": map[string]any{
			"title":       "Masih Awam Workspace API",
			"version":     "1.0.0",
			"description": "Visual full-stack builder, built-in OIDC provider, sandboxed codegen/runtime engine, and Masih Awam Assistant proxy.",
		},
		"servers": []map[string]any{
			{"url": "/", "description": "This Workspace instance"},
		},
		"tags": []map[string]any{
			{"name": "System", "description": "Liveness probe and service revision metadata."},
			{"name": "OIDC", "description": "Built-in OpenID Connect identity provider endpoints."},
			{"name": "Session", "description": "Browser sign-in, sign-out, and current user identity."},
			{"name": "Crypto", "description": "Server-side password hashing, token generation, and JWT helpers."},
			{"name": "Sandbox", "description": "Database connectors, build toolchains, and connection testing."},
			{"name": "Projects", "description": "Visual project CRUD, revisions, and uploaded media assets."},
			{"name": "Database", "description": "Per-project database connections, migrations, data explorer, and SQL console."},
			{"name": "Codegen & Runtime", "description": "1-Click Publish, code generation, test runner, live runtime proxy, and video rendering."},
			{"name": "Documents", "description": "The research and plan documents the assistant wrote for a person, kept on this machine: list, read, save and delete."},
			{"name": "Assistant", "description": "Nexus OIDC linking, chat SSE proxy, plan approval, candidate staging, verification receipts, and trace events."},
		},
		"components": map[string]any{
			"securitySchemes": map[string]any{
				"sessionCookie": map[string]any{
					"type":        "apiKey",
					"in":          "cookie",
					"name":        sessionCookie,
					"description": "HttpOnly session cookie set after signing in at /api/login or /oidc/login.",
				},
				"bearerAuth": map[string]any{
					"type":         "http",
					"scheme":       "bearer",
					"bearerFormat": "JWT / OAuth 2.0 access token",
					"description":  "Access token issued by /oidc/token (used on /oidc/userinfo).",
				},
			},
			"schemas": openapiSchemas(),
		},
		"paths": paths,
	}
}

type oaMap = map[string]any

func oaRef(name string) oaMap {
	return oaMap{"$ref": "#/components/schemas/" + name}
}

func oaArrayRef(name string) oaMap {
	return oaMap{"type": "array", "items": oaRef(name)}
}

func oaJSON(schema oaMap) oaMap {
	return oaMap{"application/json": oaMap{"schema": schema}}
}

func oaProblem(desc string) oaMap {
	return oaMap{
		"description": desc,
		"content":     oaMap{"application/problem+json": oaMap{"schema": oaRef("ProblemDetails")}},
	}
}

func oaProblemRetry(desc string) oaMap {
	return oaMap{
		"description": desc,
		"headers":     oaMap{"Retry-After": oaMap{"description": "Seconds to wait before retrying.", "schema": oaMap{"type": "string"}}},
		"content":     oaMap{"application/problem+json": oaMap{"schema": oaRef("ProblemDetails")}},
	}
}

func oaHTML(desc string) oaMap {
	return oaMap{
		"description": desc,
		"content":     oaMap{"text/html": oaMap{"schema": oaMap{"type": "string"}}},
	}
}

func oaRedirect(desc string) oaMap {
	return oaMap{
		"description": desc,
		"headers":     oaMap{"Location": oaMap{"description": "Redirect target URL.", "schema": oaMap{"type": "string"}}},
	}
}

func oaPathParam(name, desc string) oaMap {
	return oaMap{"name": name, "in": "path", "required": true, "description": desc, "schema": oaMap{"type": "string"}}
}

func oaQueryParam(name, desc string, required bool, schema oaMap) oaMap {
	return oaMap{"name": name, "in": "query", "required": required, "description": desc, "schema": schema}
}

func oaSession() []oaMap {
	return []oaMap{{"sessionCookie": []string{}}}
}

func oaSSE(desc, example string) oaMap {
	return oaMap{
		"description": desc,
		"content": oaMap{
			"text/event-stream": oaMap{
				"schema": oaMap{
					"type":        "string",
					"description": "Server-sent events stream (`event: <type>\\ndata: <JSON>`).",
				},
				"example": example,
			},
		},
	}
}

var oaErrorDescs = map[int]string{
	400: "The request could not be understood or failed input checks.",
	401: "Not signed in or invalid credentials.",
	403: "Forbidden: cross-origin/cross-site request blocked or missing permission.",
	404: "Resource not found.",
	409: "Conflict with the current state (revision, plan fingerprint, or missing toolchain).",
	413: "Request body exceeds the allowed size limit.",
	415: "Unsupported media type (send `application/json` or an allowed upload type).",
	422: "Validation failed; `errors` or `detail` explains what was wrong.",
	429: "Too many requests; honour `Retry-After`.",
	500: "Internal error; details are logged with `trace_id` and never leaked.",
	502: "Upstream dependency (Sandbox or Nexus) returned an error.",
	503: "Service or dependency unavailable; honour `Retry-After`.",
	504: "Upstream dependency timed out.",
}

func oaErrorResp(status int) oaMap {
	desc := oaErrorDescs[status]
	if desc == "" {
		desc = "Error."
	}
	if status == 429 || status == 503 {
		return oaProblemRetry(desc)
	}
	return oaProblem(desc)
}

func applyStandardOpenAPIErrors(paths map[string]any) {
	for pathStr, rawMethods := range paths {
		methods, ok := rawMethods.(oaMap)
		if !ok {
			continue
		}
		isAPI := strings.HasPrefix(pathStr, "/api/")
		isOIDCAPI := pathStr == "/oidc/token" || pathStr == "/oidc/userinfo" || pathStr == "/.well-known/openid-configuration" || pathStr == "/oidc/jwks"
		if !isAPI && !isOIDCAPI {
			continue
		}
		for method, rawOp := range methods {
			op, ok := rawOp.(oaMap)
			if !ok {
				continue
			}
			resps, ok := op["responses"].(oaMap)
			if !ok {
				continue
			}
			addErr := func(code int) {
				key := strconv.Itoa(code)
				if _, exists := resps[key]; !exists {
					resps[key] = oaErrorResp(code)
				}
			}
			addErr(500)
			if sec, hasSec := op["security"]; hasSec {
				if secSlice, ok := sec.([]oaMap); ok && len(secSlice) > 0 {
					addErr(401)
				}
			}
			isMutating := method == "post" || method == "put" || method == "patch" || method == "delete"
			isRuntimeProxy := strings.HasPrefix(pathStr, "/api/v1/runtime/")
			if isAPI && isMutating && !isRuntimeProxy {
				addErr(403)
				addErr(413)
				addErr(415)
				if _, hasBody := op["requestBody"]; hasBody {
					addErr(400)
				}
			}
			if pathStr == "/api/v1/login" || pathStr == "/api/v1/auth/check-email" || pathStr == "/api/v1/auth/setup" ||
				pathStr == "/oidc/token" || pathStr == "/api/v1/crypto" || pathStr == "/api/v1/db/test" ||
				strings.HasPrefix(pathStr, "/api/v1/projects") || pathStr == "/api/v1/ai/messages" {
				addErr(429)
			}
			if strings.HasPrefix(pathStr, "/api/v1/projects") || strings.HasPrefix(pathStr, "/api/v1/connectors") ||
				strings.HasPrefix(pathStr, "/api/v1/toolchains") || pathStr == "/api/v1/db/test" ||
				strings.HasPrefix(pathStr, "/api/v1/runtime") || pathStr == "/api/v1/runtimes" ||
				strings.HasPrefix(pathStr, "/api/v1/ai/") {
				addErr(503)
			}
			if strings.HasPrefix(pathStr, "/api/v1/connectors") || strings.HasPrefix(pathStr, "/api/v1/toolchains") ||
				pathStr == "/api/v1/db/test" || strings.HasPrefix(pathStr, "/api/v1/runtime") || pathStr == "/api/v1/runtimes" ||
				strings.HasPrefix(pathStr, "/api/v1/ai/") ||
				strings.HasSuffix(pathStr, "/publish") || strings.HasSuffix(pathStr, "/codegen") ||
				strings.HasSuffix(pathStr, "/tests/run") || strings.HasSuffix(pathStr, "/data") ||
				strings.HasSuffix(pathStr, "/query") || strings.Contains(pathStr, "/migrations") ||
				strings.HasSuffix(pathStr, "/connection") {
				addErr(502)
				addErr(504)
			}
		}
	}
}
