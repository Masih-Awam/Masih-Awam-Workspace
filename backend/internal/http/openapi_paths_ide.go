package httpapi

func openapiPathsIDE() map[string]any {
	p := oaMap{}
	sec := oaSession()
	projParam := oaPathParam("project", "Project ID.")
	genParam := oaPathParam("generation", "Snapshot generation ID.")
	obj := oaMap{"type": "object", "additionalProperties": true}
	strType := oaMap{"type": "string"}
	intType := oaMap{"type": "integer"}

	p["/api/v1/projects/{project}/ide/snapshots"] = oaMap{
		"get": oaMap{
			"tags":       []string{"Codegen & Runtime"},
			"summary":    "List Low-Code snapshots (verified, historical, draft)",
			"security":   sec,
			"parameters": []oaMap{projParam},
			"responses":  oaMap{"200": oaMap{"description": "Snapshot list.", "content": oaJSON(obj)}, "404": oaProblem("Project not found.")},
		},
	}
	p["/api/v1/projects/{project}/ide/snapshots/draft"] = oaMap{
		"post": oaMap{
			"tags":        []string{"Codegen & Runtime"},
			"summary":     "Generate an unverified draft snapshot for Low-Code inspection",
			"security":    sec,
			"parameters":  []oaMap{projParam},
			"requestBody": oaMap{"required": false, "content": oaJSON(obj)},
			"responses":   oaMap{"201": oaMap{"description": "Draft snapshot summary.", "content": oaJSON(obj)}, "403": oaProblem("Not applicable to High-Code projects.")},
		},
	}
	p["/api/v1/projects/{project}/ide/snapshots/{generation}/tree"] = oaMap{
		"get": oaMap{
			"tags":       []string{"Codegen & Runtime"},
			"summary":    "List files in a Low-Code snapshot",
			"security":   sec,
			"parameters": []oaMap{projParam, genParam},
			"responses":  oaMap{"200": oaMap{"description": "Snapshot file tree.", "content": oaJSON(obj)}, "404": oaProblem("Snapshot not found.")},
		},
	}
	p["/api/v1/projects/{project}/ide/snapshots/{generation}/file"] = oaMap{
		"get": oaMap{
			"tags":       []string{"Codegen & Runtime"},
			"summary":    "Read a file from a Low-Code snapshot",
			"security":   sec,
			"parameters": []oaMap{projParam, genParam, oaQueryParam("path", "Relative file path.", true, strType)},
			"responses":  oaMap{"200": oaMap{"description": "Snapshot file content.", "content": oaJSON(obj)}, "404": oaProblem("File not found.")},
		},
	}
	p["/api/v1/projects/{project}/ide/snapshots/{generation}/search"] = oaMap{
		"get": oaMap{
			"tags":       []string{"Codegen & Runtime"},
			"summary":    "Search text inside a Low-Code snapshot",
			"security":   sec,
			"parameters": []oaMap{projParam, genParam, oaQueryParam("q", "Search query.", true, strType)},
			"responses":  oaMap{"200": oaMap{"description": "Search matches.", "content": oaJSON(obj)}},
		},
	}
	p["/api/v1/projects/{project}/files/tree"] = oaMap{
		"get": oaMap{
			"tags":       []string{"Projects"},
			"summary":    "Get High-Code canonical source tree",
			"security":   sec,
			"parameters": []oaMap{projParam},
			"responses":  oaMap{"200": oaMap{"description": "Source file tree.", "content": oaJSON(obj)}, "403": oaProblem("Low-Code projects are read-only.")},
		},
	}
	p["/api/v1/projects/{project}/files/content"] = oaMap{
		"get": oaMap{
			"tags":       []string{"Projects"},
			"summary":    "Read a High-Code canonical source file",
			"security":   sec,
			"parameters": []oaMap{projParam, oaQueryParam("path", "Relative file path.", true, strType), oaQueryParam("revision", "Optional revision number.", false, intType)},
			"responses":  oaMap{"200": oaMap{"description": "Source file content.", "content": oaJSON(obj)}, "404": oaProblem("File not found.")},
		},
	}
	p["/api/v1/projects/{project}/files/search"] = oaMap{
		"get": oaMap{
			"tags":       []string{"Projects"},
			"summary":    "Search text across High-Code canonical source",
			"security":   sec,
			"parameters": []oaMap{projParam, oaQueryParam("q", "Search query.", true, strType)},
			"responses":  oaMap{"200": oaMap{"description": "Search matches.", "content": oaJSON(obj)}},
		},
	}
	p["/api/v1/projects/{project}/files/changeset"] = oaMap{
		"post": oaMap{
			"tags":        []string{"Projects"},
			"summary":     "Apply atomic OCC-checked source changeset",
			"security":    sec,
			"parameters":  []oaMap{projParam},
			"requestBody": oaMap{"required": true, "content": oaJSON(obj)},
			"responses":   oaMap{"200": oaMap{"description": "Committed revision metadata.", "content": oaJSON(obj)}, "403": oaProblem("Low-Code projects are read-only."), "409": oaProblem("Revision conflict.")},
		},
	}
	p["/api/v1/projects/{project}/files/history"] = oaMap{
		"get": oaMap{
			"tags":       []string{"Projects"},
			"summary":    "List High-Code source revision history",
			"security":   sec,
			"parameters": []oaMap{projParam},
			"responses":  oaMap{"200": oaMap{"description": "Revision history.", "content": oaJSON(obj)}},
		},
	}
	p["/api/v1/projects/{project}/files/diff"] = oaMap{
		"get": oaMap{
			"tags":       []string{"Projects"},
			"summary":    "Diff two High-Code source revisions",
			"security":   sec,
			"parameters": []oaMap{projParam, oaQueryParam("from", "Base revision.", false, intType), oaQueryParam("to", "Target revision.", false, intType)},
			"responses":  oaMap{"200": oaMap{"description": "Unified diff.", "content": oaJSON(obj)}},
		},
	}
	p["/api/v1/projects/{project}/files/revert"] = oaMap{
		"post": oaMap{
			"tags":        []string{"Projects"},
			"summary":     "Revert High-Code source tree to a prior revision",
			"security":    sec,
			"parameters":  []oaMap{projParam},
			"requestBody": oaMap{"required": true, "content": oaJSON(obj)},
			"responses":   oaMap{"200": oaMap{"description": "New revision metadata.", "content": oaJSON(obj)}, "409": oaProblem("Revision conflict.")},
		},
	}
	p["/api/v1/projects/{project}/ide/capabilities"] = oaMap{
		"get": oaMap{
			"tags":       []string{"Codegen & Runtime"},
			"summary":    "Discover real host sandbox, toolchain, and LSP capabilities",
			"security":   sec,
			"parameters": []oaMap{projParam},
			"responses":  oaMap{"200": oaMap{"description": "Capability matrix.", "content": oaJSON(obj)}},
		},
	}
	p["/api/v1/projects/{project}/ide/jobs"] = oaMap{
		"get": oaMap{
			"tags":       []string{"Codegen & Runtime"},
			"summary":    "List High-Code sandboxed execution jobs",
			"security":   sec,
			"parameters": []oaMap{projParam},
			"responses":  oaMap{"200": oaMap{"description": "Job history.", "content": oaJSON(obj)}},
		},
		"post": oaMap{
			"tags":        []string{"Codegen & Runtime"},
			"summary":     "Start an explicit opt-in High-Code sandboxed job",
			"security":    sec,
			"parameters":  []oaMap{projParam},
			"requestBody": oaMap{"required": true, "content": oaJSON(obj)},
			"responses":   oaMap{"202": oaMap{"description": "Started job record.", "content": oaJSON(obj)}, "403": oaProblem("Denied by policy or mode.")},
		},
	}
	jobParam := oaPathParam("jobId", "Job ID.")
	p["/api/v1/projects/{project}/ide/jobs/{jobId}"] = oaMap{
		"get": oaMap{
			"tags":       []string{"Codegen & Runtime"},
			"summary":    "Get High-Code sandbox job status and bounded output",
			"security":   sec,
			"parameters": []oaMap{projParam, jobParam, oaQueryParam("offset", "Output byte offset.", false, intType)},
			"responses":  oaMap{"200": oaMap{"description": "Job detail.", "content": oaJSON(obj)}, "404": oaProblem("Job not found.")},
		},
	}
	p["/api/v1/projects/{project}/ide/jobs/{jobId}/stream"] = oaMap{
		"get": oaMap{
			"tags":       []string{"Codegen & Runtime"},
			"summary":    "Stream bounded sandbox job output via SSE",
			"security":   sec,
			"parameters": []oaMap{projParam, jobParam},
			"responses":  oaMap{"200": oaMap{"description": "SSE job output stream.", "content": oaJSON(obj)}},
		},
	}
	p["/api/v1/projects/{project}/ide/jobs/{jobId}/cancel"] = oaMap{
		"post": oaMap{
			"tags":        []string{"Codegen & Runtime"},
			"summary":     "Cancel a running High-Code sandbox job",
			"security":    sec,
			"parameters":  []oaMap{projParam, jobParam},
			"requestBody": oaMap{"required": false, "content": oaJSON(obj)},
			"responses":   oaMap{"200": oaMap{"description": "Job record.", "content": oaJSON(obj)}},
		},
	}
	p["/api/v1/projects/{project}/ide/cache/evict"] = oaMap{
		"post": oaMap{
			"tags":        []string{"Codegen & Runtime"},
			"summary":     "Evict disposable per-project dependency/build caches",
			"security":    sec,
			"parameters":  []oaMap{projParam},
			"requestBody": oaMap{"required": false, "content": oaJSON(obj)},
			"responses":   oaMap{"200": oaMap{"description": "Evicted status.", "content": oaJSON(obj)}},
		},
	}
	p["/api/v1/projects/{project}/ide/lsp/status"] = oaMap{
		"get": oaMap{
			"tags":       []string{"Codegen & Runtime"},
			"summary":    "List supervised language server status for High-Code project",
			"security":   sec,
			"parameters": []oaMap{projParam},
			"responses":  oaMap{"200": oaMap{"description": "LSP status.", "content": oaJSON(obj)}},
		},
	}
	p["/api/v1/projects/{project}/ide/lsp/diagnostics"] = oaMap{
		"post": oaMap{
			"tags":        []string{"Codegen & Runtime"},
			"summary":     "Get sanitized LSP diagnostics for a High-Code file",
			"security":    sec,
			"parameters":  []oaMap{projParam},
			"requestBody": oaMap{"required": true, "content": oaJSON(obj)},
			"responses":   oaMap{"200": oaMap{"description": "LSP diagnostics.", "content": oaJSON(obj)}},
		},
	}
	p["/api/v1/projects/{project}/ide/lsp/hover"] = oaMap{
		"post": oaMap{
			"tags":        []string{"Codegen & Runtime"},
			"summary":     "Get LSP hover information for a High-Code file position",
			"security":    sec,
			"parameters":  []oaMap{projParam},
			"requestBody": oaMap{"required": true, "content": oaJSON(obj)},
			"responses":   oaMap{"200": oaMap{"description": "LSP hover result.", "content": oaJSON(obj)}},
		},
	}
	p["/api/v1/projects/{project}/ide/lsp/completion"] = oaMap{
		"post": oaMap{
			"tags":        []string{"Codegen & Runtime"},
			"summary":     "Get bounded LSP completions for a High-Code file position",
			"security":    sec,
			"parameters":  []oaMap{projParam},
			"requestBody": oaMap{"required": true, "content": oaJSON(obj)},
			"responses":   oaMap{"200": oaMap{"description": "LSP completions.", "content": oaJSON(obj)}},
		},
	}
	p["/api/v1/projects/{project}/ide/lsp/definition"] = oaMap{
		"post": oaMap{
			"tags":        []string{"Codegen & Runtime"},
			"summary":     "Get sanitized LSP go-to-definition locations for a High-Code file position",
			"security":    sec,
			"parameters":  []oaMap{projParam},
			"requestBody": oaMap{"required": true, "content": oaJSON(obj)},
			"responses":   oaMap{"200": oaMap{"description": "LSP definition locations.", "content": oaJSON(obj)}},
		},
	}
	grantParam := oaPathParam("grantId", "Execution grant ID.")
	p["/api/v1/projects/{project}/ide/grants"] = oaMap{
		"get": oaMap{
			"tags":       []string{"Codegen & Runtime"},
			"summary":    "List scoped execution grants, dev sessions, and audit events",
			"security":   sec,
			"parameters": []oaMap{projParam},
			"responses":  oaMap{"200": oaMap{"description": "Grants and audit log.", "content": oaJSON(obj)}},
		},
		"post": oaMap{
			"tags":        []string{"Codegen & Runtime"},
			"summary":     "Issue a scoped execution grant or reusable dev session",
			"security":    sec,
			"parameters":  []oaMap{projParam},
			"requestBody": oaMap{"required": true, "content": oaJSON(obj)},
			"responses":   oaMap{"201": oaMap{"description": "Issued grant.", "content": oaJSON(obj)}, "403": oaProblem("Policy denied.")},
		},
	}
	p["/api/v1/projects/{project}/ide/grants/{grantId}/revoke"] = oaMap{
		"post": oaMap{
			"tags":        []string{"Codegen & Runtime"},
			"summary":     "Revoke an active execution grant or dev session",
			"security":    sec,
			"parameters":  []oaMap{projParam, grantParam},
			"requestBody": oaMap{"required": false, "content": oaJSON(obj)},
			"responses":   oaMap{"200": oaMap{"description": "Revoked grant.", "content": oaJSON(obj)}},
		},
	}
	return p
}
