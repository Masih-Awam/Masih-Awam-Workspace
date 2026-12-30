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
	p["/api/v1/projects/{project}/ide/workspace"] = oaMap{
		"get": oaMap{
			"tags":       []string{"Codegen & Runtime"},
			"summary":    "Discover revision-bound project components and repository instructions",
			"security":   sec,
			"parameters": []oaMap{projParam, oaQueryParam("revision", "Optional committed revision.", false, intType), oaQueryParam("target", "Optional repository-relative target path.", false, strType), oaQueryParam("component", "Optional component ID.", false, strType)},
			"responses":  oaMap{"200": oaMap{"description": "Workspace discovery snapshot.", "content": oaJSON(obj)}, "404": oaProblem("Revision not found.")},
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
			"summary":     "Issue a scoped execution grant or reusable dev session (optional persisted component scope)",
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
	p["/api/v1/projects/{project}/ide/makefile"] = oaMap{
		"get": oaMap{
			"tags":       []string{"Codegen & Runtime"},
			"summary":    "Discover revision- and component-aware Makefile targets for High-Code project",
			"security":   sec,
			"parameters": []oaMap{projParam, oaQueryParam("component", "Optional component ID; omitted prefers root orchestration Makefile.", false, strType), oaQueryParam("revision", "Optional committed revision.", false, intType)},
			"responses":  oaMap{"200": oaMap{"description": "Discovered Makefile targets, availability metadata, or selectionRequired.", "content": oaJSON(obj)}, "400": oaProblem("Invalid revision or component.")},
		},
	}
	annParam := oaPathParam("annotationId", "Annotation ID.")
	rndParam := oaPathParam("renderId", "Media render ID.")
	for _, r := range []struct{ path, method, summary string }{
		{"/api/v1/projects/{project}/ide/workload", "get", "Describe High-Code workload profile and applicable tabs"},
		{"/api/v1/projects/{project}/ide/preview/start", "post", "Start isolated High-Code preview server"},
		{"/api/v1/projects/{project}/ide/preview/stop", "post", "Stop isolated High-Code preview server"},
		{"/api/v1/projects/{project}/ide/preview/status", "get", "Get isolated preview status"},
		{"/api/v1/projects/{project}/ide/preview/logs", "get", "Get bounded preview server logs"},
		{"/api/v1/projects/{project}/ide/preview/request", "post", "Run bounded preview-only API request"},
		{"/api/v1/projects/{project}/ide/openapi", "get", "Inspect project OpenAPI 3.1.0 specification"},
		{"/api/v1/projects/{project}/ide/openapi/spec", "get", "Download project OpenAPI JSON specification"},
		{"/api/v1/projects/{project}/ide/openapi/docs", "get", "Render Scalar API Reference for project OpenAPI"},
		{"/api/v1/projects/{project}/ide/openapi/verify", "post", "Run OpenAPI 3.1.0 contract verification against running preview"},
		{"/api/v1/projects/{project}/ide/sql/inspect", "get", "Inspect static SQL schema hints and migration plan"},
		{"/api/v1/projects/{project}/ide/sql/query", "post", "Run connector-native read-only SQLite inspection query"},
		{"/api/v1/projects/{project}/ide/sql/migrate", "post", "Verify AGENTS.md §6 raw SQL migration gate"},
		{"/api/v1/projects/{project}/ide/media", "get", "Inspect media specification and render history"},
		{"/api/v1/projects/{project}/ide/media/render", "post", "Run bounded sandboxed media render"},
		{"/api/v1/projects/{project}/ide/media/cancel", "post", "Cancel active media render"},
		{"/api/v1/projects/{project}/ide/verify", "post", "Run trusted source-first verification"},
		{"/api/v1/projects/{project}/ide/verify/receipts", "get", "List source verification receipts"},
		{"/api/v1/projects/{project}/ide/publish", "post", "Publish a verified source revision atomically"},
		{"/api/v1/projects/{project}/ide/publish/current", "get", "Get current published source artifact"},
		{"/api/v1/projects/{project}/ide/export.zip", "get", "Export safe editable source archive"},
	} {
		op := oaMap{"tags": []string{"Codegen & Runtime"}, "summary": r.summary, "security": sec, "parameters": []oaMap{projParam}, "responses": oaMap{"200": oaMap{"description": "OK.", "content": oaJSON(obj)}}}
		if r.method == "post" {
			op["requestBody"] = oaMap{"required": false, "content": oaJSON(obj)}
		}
		p[r.path] = oaMap{r.method: op}
	}
	p["/api/v1/projects/{project}/ide/preview/proxy"] = oaMap{"get": oaMap{"tags": []string{"Codegen & Runtime"}, "summary": "Proxy isolated preview root", "security": sec, "parameters": []oaMap{projParam}, "responses": oaMap{"200": oaMap{"description": "Proxied response.", "content": oaJSON(obj)}}}}
	p["/api/v1/projects/{project}/ide/preview/proxy/{proxyPath}"] = oaMap{"get": oaMap{"tags": []string{"Codegen & Runtime"}, "summary": "Proxy isolated preview subpath", "security": sec, "parameters": []oaMap{projParam, oaPathParam("proxyPath", "Subpath.")}, "responses": oaMap{"200": oaMap{"description": "Proxied response.", "content": oaJSON(obj)}}}}
	p["/api/v1/projects/{project}/ide/annotations"] = oaMap{
		"get":  oaMap{"tags": []string{"Codegen & Runtime"}, "summary": "List dev-only Agentation annotations", "security": sec, "parameters": []oaMap{projParam}, "responses": oaMap{"200": oaMap{"description": "Annotations.", "content": oaJSON(obj)}}},
		"post": oaMap{"tags": []string{"Codegen & Runtime"}, "summary": "Create dev-only Agentation annotation", "security": sec, "parameters": []oaMap{projParam}, "requestBody": oaMap{"required": true, "content": oaJSON(obj)}, "responses": oaMap{"201": oaMap{"description": "Created.", "content": oaJSON(obj)}}},
	}
	p["/api/v1/projects/{project}/ide/annotations/{annotationId}"] = oaMap{"patch": oaMap{"tags": []string{"Codegen & Runtime"}, "summary": "Update or resolve Agentation annotation", "security": sec, "parameters": []oaMap{projParam, annParam}, "requestBody": oaMap{"required": true, "content": oaJSON(obj)}, "responses": oaMap{"200": oaMap{"description": "Updated.", "content": oaJSON(obj)}}}}
	p["/api/v1/projects/{project}/ide/media/artifact/{renderId}"] = oaMap{"get": oaMap{"tags": []string{"Codegen & Runtime"}, "summary": "Download rendered media artifact", "security": sec, "parameters": []oaMap{projParam, rndParam}, "responses": oaMap{"200": oaMap{"description": "Media artifact.", "content": oaJSON(obj)}}}}
	artParam := oaPathParam("artifactId", "Artifact ID.")
	p["/api/v1/projects/{project}/ide/artifacts"] = oaMap{
		"get": oaMap{"tags": []string{"Codegen & Runtime"}, "summary": "List collected High-Code job artifacts and declared targets", "security": sec, "parameters": []oaMap{projParam}, "responses": oaMap{"200": oaMap{"description": "Artifact list.", "content": oaJSON(obj)}}},
	}
	p["/api/v1/projects/{project}/ide/artifacts/{artifactId}"] = oaMap{
		"get":    oaMap{"tags": []string{"Codegen & Runtime"}, "summary": "Inspect a High-Code artifact record", "security": sec, "parameters": []oaMap{projParam, artParam}, "responses": oaMap{"200": oaMap{"description": "Artifact record.", "content": oaJSON(obj)}, "404": oaProblem("Artifact not found.")}},
		"delete": oaMap{"tags": []string{"Codegen & Runtime"}, "summary": "Delete a High-Code artifact", "security": sec, "parameters": []oaMap{projParam, artParam}, "responses": oaMap{"200": oaMap{"description": "Deleted.", "content": oaJSON(obj)}, "404": oaProblem("Artifact not found.")}},
	}
	p["/api/v1/projects/{project}/ide/artifacts/{artifactId}/content"] = oaMap{
		"get":  oaMap{"tags": []string{"Codegen & Runtime"}, "summary": "Stream or range-seek a validated High-Code artifact", "security": sec, "parameters": []oaMap{projParam, artParam}, "responses": oaMap{"200": oaMap{"description": "Artifact bytes.", "content": oaMap{"application/octet-stream": oaMap{"schema": oaMap{"type": "string", "format": "binary"}}}}, "206": oaMap{"description": "Partial byte range.", "content": oaMap{"application/octet-stream": oaMap{"schema": oaMap{"type": "string", "format": "binary"}}}}, "416": oaProblem("Range not satisfiable.")}},
		"head": oaMap{"tags": []string{"Codegen & Runtime"}, "summary": "Inspect artifact headers and byte length", "security": sec, "parameters": []oaMap{projParam, artParam}, "responses": oaMap{"200": oaMap{"description": "Artifact headers.", "content": oaMap{"application/octet-stream": oaMap{"schema": oaMap{"type": "string", "format": "binary"}}}}}},
	}
	p["/api/v1/projects/{project}/ide/artifacts/{artifactId}/preview"] = oaMap{
		"get": oaMap{"tags": []string{"Codegen & Runtime"}, "summary": "Get safe script-free document preview for PDF, DOCX, or PPTX artifacts", "security": sec, "parameters": []oaMap{projParam, artParam}, "responses": oaMap{"200": oaMap{"description": "Document preview payload.", "content": oaJSON(obj)}}},
	}
	p["/api/v1/projects/{project}/ide/artifacts/{artifactId}/preview/page/{page}"] = oaMap{
		"get": oaMap{"tags": []string{"Codegen & Runtime"}, "summary": "Stream a sandbox-rendered PNG page for a PDF artifact", "security": sec, "parameters": []oaMap{projParam, artParam, oaPathParam("page", "1-based page number.")}, "responses": oaMap{"200": oaMap{"description": "PNG page image.", "content": oaMap{"image/png": oaMap{"schema": oaMap{"type": "string", "format": "binary"}}}}}},
	}
	p["/api/v1/projects/{project}/ide/timeline"] = oaMap{
		"get": oaMap{"tags": []string{"Codegen & Runtime"}, "summary": "Inspect canonical manual subtitle timeline source", "security": sec, "parameters": []oaMap{projParam}, "responses": oaMap{"200": oaMap{"description": "Subtitle timeline state.", "content": oaJSON(obj)}}},
		"put": oaMap{"tags": []string{"Codegen & Runtime"}, "summary": "Validate and commit canonical subtitle timeline source with OCC", "security": sec, "parameters": []oaMap{projParam}, "requestBody": oaMap{"required": true, "content": oaJSON(obj)}, "responses": oaMap{"200": oaMap{"description": "Committed subtitle timeline.", "content": oaJSON(obj)}}},
	}
	return p
}
