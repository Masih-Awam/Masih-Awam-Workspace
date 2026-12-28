package httpapi

func openapiPathsRuntimeAndAI() map[string]any {
	p := oaMap{}
	sec := oaSession()
	projParam := oaPathParam("project", "Project ID.")

	p["/api/v1/projects/{project}/publish"] = oaMap{
		"post": oaMap{
			"tags":       []string{"Codegen & Runtime"},
			"summary":    "1-Click Publish (migrate, generate, verify, and start runtime)",
			"security":   sec,
			"parameters": []oaMap{projParam},
			"responses":  oaMap{"200": oaMap{"description": "Publish result.", "content": oaJSON(oaRef("PublishResult"))}, "409": oaProblem("Toolchain or connection missing.")},
		},
	}
	p["/api/v1/projects/{project}/codegen"] = oaMap{
		"post": oaMap{
			"tags":        []string{"Codegen & Runtime"},
			"summary":     "Generate and verify project code",
			"security":    sec,
			"parameters":  []oaMap{projParam},
			"requestBody": oaMap{"required": false, "content": oaJSON(oaRef("CodegenRequest"))},
			"responses":   oaMap{"200": oaMap{"description": "Codegen & verification artifact.", "content": oaJSON(oaRef("CodegenArtifact"))}, "409": oaProblem("Toolchain not installed."), "500": oaProblem("Codegen failed.")},
		},
	}
	p["/api/v1/projects/{project}/codegen/latest"] = oaMap{
		"get": oaMap{
			"tags":       []string{"Codegen & Runtime"},
			"summary":    "Get latest codegen artifact",
			"security":   sec,
			"parameters": []oaMap{projParam},
			"responses":  oaMap{"200": oaMap{"description": "Latest artifact.", "content": oaJSON(oaRef("CodegenArtifact"))}, "404": oaProblem("No artifact yet.")},
		},
	}
	p["/api/v1/projects/{project}/codegen/download"] = oaMap{
		"get": oaMap{
			"tags":       []string{"Codegen & Runtime"},
			"summary":    "Download generated project ZIP",
			"security":   sec,
			"parameters": []oaMap{projParam},
			"responses":  oaMap{"200": oaMap{"description": "ZIP archive.", "content": oaMap{"application/zip": oaMap{"schema": oaMap{"type": "string", "format": "binary"}}}}, "404": oaProblem("No artifact yet.")},
		},
	}
	p["/api/v1/projects/{project}/tests/run"] = oaMap{
		"post": oaMap{
			"tags":        []string{"Codegen & Runtime"},
			"summary":     "Run generated tests in sandbox",
			"security":    sec,
			"parameters":  []oaMap{projParam},
			"requestBody": oaMap{"required": false, "content": oaJSON(oaRef("TestRunRequest"))},
			"responses":   oaMap{"200": oaMap{"description": "Test run result and signed receipt.", "content": oaJSON(oaRef("TestRunResult"))}, "409": oaProblem("Toolchain not installed.")},
		},
	}
	p["/api/v1/projects/{project}/runtime/start"] = oaMap{
		"post": oaMap{
			"tags":       []string{"Codegen & Runtime"},
			"summary":    "Start project runtime",
			"security":   sec,
			"parameters": []oaMap{projParam},
			"responses":  oaMap{"200": oaMap{"description": "Runtime status.", "content": oaJSON(oaRef("RuntimeStatus"))}},
		},
	}
	p["/api/v1/projects/{project}/runtime/stop"] = oaMap{
		"post": oaMap{
			"tags":       []string{"Codegen & Runtime"},
			"summary":    "Stop project runtime",
			"security":   sec,
			"parameters": []oaMap{projParam},
			"responses":  oaMap{"200": oaMap{"description": "Stopped runtime status.", "content": oaJSON(oaRef("RuntimeStatus"))}},
		},
	}
	p["/api/v1/projects/{project}/runtime/status"] = oaMap{
		"get": oaMap{
			"tags":       []string{"Codegen & Runtime"},
			"summary":    "Get project runtime status",
			"security":   sec,
			"parameters": []oaMap{projParam},
			"responses":  oaMap{"200": oaMap{"description": "Runtime status.", "content": oaJSON(oaRef("RuntimeStatus"))}},
		},
	}
	p["/api/v1/runtimes"] = oaMap{
		"get": oaMap{
			"tags":      []string{"Codegen & Runtime"},
			"summary":   "List all runtime statuses",
			"security":  sec,
			"responses": oaMap{"200": oaMap{"description": "Statuses list.", "content": oaJSON(oaArrayRef("RuntimeStatus"))}},
		},
	}
	p["/api/v1/runtime/identity"] = oaMap{
		"get": oaMap{
			"tags":        []string{"System"},
			"summary":     "Token-authenticated local runtime ownership identity probe",
			"description": "Requires the per-launch token from mode-0600 instance metadata in the X-Mawam-Runtime-Token header; returns 404 otherwise.",
			"parameters":  []oaMap{{"name": "X-Mawam-Runtime-Token", "in": "header", "required": true, "description": "Runtime metadata token.", "schema": oaMap{"type": "string"}}},
			"responses":   oaMap{"200": oaMap{"description": "Runtime identity payload.", "content": oaJSON(oaMap{"type": "object"})}, "404": oaProblem("Runtime identity is not enabled or the token is invalid.")},
		},
	}
	p["/api/v1/runtime/{project}/{proxyPath}"] = oaMap{
		"get": oaMap{
			"tags":        []string{"Codegen & Runtime"},
			"summary":     "Proxy request to project runtime",
			"description": "Forwards `GET`, `POST`, `PUT`, `PATCH`, and `DELETE` requests (at root `/api/v1/runtime/{project}` or any `{proxyPath}`) to the running project server.",
			"security":    sec,
			"parameters":  []oaMap{projParam, oaPathParam("proxyPath", "Sub-path forwarded to the running project server.")},
			"responses":   oaMap{"200": oaMap{"description": "Proxied upstream response.", "content": oaMap{"application/json": oaMap{"schema": oaMap{"type": "object", "additionalProperties": true}}}}, "502": oaProblem("Runtime proxy failed.")},
		},
	}

	return p
}
