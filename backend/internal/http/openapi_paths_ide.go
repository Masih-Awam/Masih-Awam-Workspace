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
	return p
}
