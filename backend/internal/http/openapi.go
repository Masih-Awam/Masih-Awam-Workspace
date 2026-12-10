package httpapi

import (
	"encoding/json"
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
	return map[string]any{
		"openapi": "3.1.0",
		"info": map[string]any{
			"title":       "Masih Awam Workspace API",
			"version":     "0.1.0",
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
