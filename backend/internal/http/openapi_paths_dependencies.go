package httpapi

// openapiPathsDependencies documents the High-Code dependency graph, explanation,
// revision diff, opt-in OSV audit and agent evidence endpoints.
func openapiPathsDependencies() map[string]any {
	p := oaMap{}
	sec := oaSession()
	projParam := oaPathParam("project", "Project ID.")
	auditParam := oaPathParam("id", "Audit operation ID.")
	obj := oaMap{"type": "object", "additionalProperties": true}
	strType := oaMap{"type": "string"}
	intType := oaMap{"type": "integer"}

	p["/api/v1/projects/{project}/dependencies"] = oaMap{
		"get": oaMap{
			"tags":        []string{"Projects"},
			"summary":     "Inspect project dependency graph and vulnerability audit summary",
			"description": "Low-Code preserves the legacy DependencyAuditReport shape. High-Code returns the revision-bound normalized graph summary, bounded list preview, consent preview and latest audit metadata without any network scan. Attached audit metadata is returned only when its persisted scope identity (rootId, scope and scopeDigest) exactly matches the resolved graph snapshot and requested optional rootId; legacy records without scope metadata are not attached.",
			"security":    sec,
			"parameters": []oaMap{
				projParam,
				oaQueryParam("revision", "Optional explicit committed High-Code revision.", false, intType),
				oaQueryParam("rootId", "Optional dependency root identifier.", false, strType),
				oaQueryParam("filter", "Optional list filter: direct, transitive, findings, unresolved.", false, strType),
				oaQueryParam("q", "Optional package search query.", false, strType),
				oaQueryParam("cursor", "Optional list offset (200 records per page).", false, intType),
			},
			"responses": oaMap{
				"200": oaMap{"description": "Dependency graph summary or legacy Low-Code audit report.", "content": oaJSON(obj)},
				"403": oaProblem("Project access denied."),
				"404": oaProblem("Project not found."),
			},
		},
	}
	p["/api/v1/projects/{project}/dependencies/graph"] = oaMap{
		"get": oaMap{
			"tags":        []string{"Projects"},
			"summary":     "Read bounded High-Code dependency graph page or focused neighborhood",
			"description": "Read-only from the immutable committed source revision; never scans OSV or mutates source. Responses are capped to interactive node/edge limits with coverage counters and cursor pagination. Audit metadata is attached only when its persisted rootId/scope/scopeDigest exactly matches the requested trimmed rootId and graph snapshot.",
			"security":    sec,
			"parameters": []oaMap{
				projParam,
				oaQueryParam("revision", "Optional explicit committed revision.", false, intType),
				oaQueryParam("rootId", "Optional dependency root identifier.", false, strType),
				oaQueryParam("nodeId", "Optional dependency instance id to focus a neighborhood.", false, strType),
				oaQueryParam("depth", "Neighborhood depth when nodeId is provided (default 2, max 6).", false, intType),
				oaQueryParam("cursor", "Optional page number cursor.", false, intType),
			},
			"responses": oaMap{
				"200": oaMap{"description": "Normalized bounded dependency graph.", "content": oaJSON(obj)},
				"403": oaProblem("Low-Code projects use the legacy endpoint."),
				"404": oaProblem("Project or revision not found."),
				"409": oaProblem("Revision conflict."),
				"413": oaProblem("Graph size limit exceeded; partial result returned on the summary endpoint."),
			},
		},
	}
	p["/api/v1/projects/{project}/dependencies/explain"] = oaMap{
		"get": oaMap{
			"tags":        []string{"Projects"},
			"summary":     "Explain one High-Code dependency instance with bounded paths and impact",
			"description": "Returns immediate parents/children, bounded root-to-instance paths, and reverse dependent impact paths. Cycle-safe and bounded to 10 paths and 20 hops.",
			"security":    sec,
			"parameters": []oaMap{
				projParam,
				oaQueryParam("nodeId", "Dependency instance id.", true, strType),
				oaQueryParam("revision", "Optional explicit committed revision.", false, intType),
			},
			"responses": oaMap{
				"200": oaMap{"description": "Dependency explanation.", "content": oaJSON(obj)},
				"400": oaProblem("nodeId is required."),
				"404": oaProblem("Dependency instance not found in this revision."),
			},
		},
	}
	p["/api/v1/projects/{project}/dependencies/diff"] = oaMap{
		"get": oaMap{
			"tags":        []string{"Projects"},
			"summary":     "Compare High-Code dependency graphs between two immutable revisions",
			"description": "Reports added, removed, changed and unknown instances, edge changes, and advisory changes only when comparable completed audits exist.",
			"security":    sec,
			"parameters": []oaMap{
				projParam,
				oaQueryParam("from", "Base revision number.", true, intType),
				oaQueryParam("to", "Target revision number.", true, intType),
				oaQueryParam("rootId", "Optional dependency root identifier.", false, strType),
			},
			"responses": oaMap{
				"200": oaMap{"description": "Revision dependency diff.", "content": oaJSON(obj)},
				"400": oaProblem("Both from and to revisions are required."),
				"404": oaProblem("Revision not found."),
			},
		},
	}
	p["/api/v1/projects/{project}/dependencies/audit-preview"] = oaMap{
		"get": oaMap{
			"tags":        []string{"Projects"},
			"summary":     "Read paginated complete disclosure preview for High-Code dependency OSV audit",
			"description": "Returns the exact snapshot/evidence/root binding, scope digest, eligible count, paginated eligible public coordinates, and exclusions. Page bounds are validated before offset arithmetic; out-of-range or extreme cursor values return 400 invalid_cursor. No network request is made to OSV.",
			"security":    sec,
			"parameters": []oaMap{
				projParam,
				oaQueryParam("revision", "Optional explicit committed revision.", false, intType),
				oaQueryParam("rootId", "Optional dependency root identifier.", false, strType),
				oaQueryParam("cursor", "Optional 1-based page number (50 coordinates per page).", false, intType),
			},
			"responses": oaMap{
				"200": oaMap{"description": "Complete paginated disclosure preview and scope digest.", "content": oaJSON(obj)},
				"400": oaProblem("Invalid preview cursor."),
				"404": oaProblem("Project or revision not found."),
			},
		},
	}
	p["/api/v1/projects/{project}/dependencies/audit-consents"] = oaMap{
		"post": oaMap{
			"tags":        []string{"Projects"},
			"summary":     "Create an authenticated user-approved OSV disclosure consent record",
			"description": "Binds the authenticated actor, project, exact snapshot/evidence identity, optional root and approved coordinate scope digest/count for 10 minutes. A consent record is required before any OSV network scan; confirm=true alone is insufficient. If the previewed scope changed, the request fails with consent_scope_changed.",
			"security":    sec,
			"parameters":  []oaMap{projParam},
			"requestBody": oaMap{
				"required": true,
				"content": oaJSON(oaMap{"type": "object", "required": []string{"revision", "scope", "eligibleCount", "scopeDigest"}, "properties": oaMap{
					"revision":      oaMap{"type": "integer", "description": "Exact committed revision from the reviewed preview."},
					"rootId":        oaMap{"type": "string", "description": "Optional dependency root from the reviewed preview."},
					"scope":         oaMap{"type": "string", "enum": []string{"all_eligible"}, "description": "Explicit reviewed all-eligible scope."},
					"eligibleCount": oaMap{"type": "integer", "description": "Eligible coordinate count from the reviewed preview."},
					"scopeDigest":   oaMap{"type": "string", "description": "Opaque digest binding snapshot, evidence, root and approved coordinates."},
				}}),
			},
			"responses": oaMap{
				"201": oaMap{"description": "User-approved consent record bound to actor/project/snapshot/scope.", "content": oaJSON(obj)},
				"400": oaProblem("Invalid consent request."),
				"409": oaProblem("Previewed scope changed or no longer matches the current snapshot/evidence (consent_scope_changed)."),
				"422": oaProblem("No eligible public coordinates in the selected scope."),
			},
		},
	}
	p["/api/v1/projects/{project}/dependencies/audits"] = oaMap{
		"post": oaMap{
			"tags":        []string{"Projects"},
			"summary":     "Start an explicit opt-in OSV vulnerability scan for a user-approved disclosure scope",
			"description": "Requires an unexpired user-approved consentId bound to the authenticated actor, project, exact snapshot/evidence and approved coordinate scope, plus confirm=true. confirm=true alone is rejected. Coordinates cannot be added or changed at scan start. Concurrent same-scope starts singleflight to one audit; scan admission is bounded to 2 running and 4 queued operations, with retryable 429 scan_queue_full backpressure. Sends only approved exact public ecosystem/name/version coordinates to api.osv.dev. Never sends source, credentials, file paths or project identifiers. Returns 202 while scanning or 200 for a cached/completed result.",
			"security":    sec,
			"parameters":  []oaMap{projParam},
			"requestBody": oaMap{
				"required": true,
				"content": oaJSON(oaMap{"type": "object", "required": []string{"consentId", "confirm"}, "properties": oaMap{
					"consentId":   oaMap{"type": "string", "description": "User-approved server-side consent record id for this actor/project/snapshot/scope."},
					"revision":    oaMap{"type": "integer", "description": "Optional committed revision; must match the consent record."},
					"rootId":      oaMap{"type": "string", "description": "Optional dependency root; must match the consent record."},
					"coordinates": oaMap{"type": "array", "items": oaMap{"type": "object"}, "description": "Must be omitted; approved coordinates are bound server-side and cannot be widened or changed."},
					"confirm":     oaMap{"type": "boolean", "description": "Must be true together with the approved consentId."},
				}}),
			},
			"responses": oaMap{
				"200": oaMap{"description": "Reusable completed audit or terminal result.", "content": oaJSON(obj), "headers": oaMap{"Location": oaMap{"description": "Audit resource location.", "schema": oaMap{"type": "string"}}}},
				"202": oaMap{"description": "Accepted asynchronous scan.", "content": oaJSON(obj), "headers": oaMap{"Location": oaMap{"description": "Audit resource location.", "schema": oaMap{"type": "string"}}}},
				"400": oaProblem("Invalid request or missing explicit user-approved consent (consent_required)."),
				"403": oaProblem("Consent belongs to a different actor or project."),
				"409": oaProblem("Consent expired or approved snapshot/scope changed (consent_scope_changed / consent_expired)."),
				"422": oaProblem("No eligible public coordinates in the selected scope."),
				"429": oaProblemRetry("Bounded OSV scan admission queue is full (scan_queue_full); honour Retry-After and retry after in-flight scans complete."),
			},
		},
	}
	p["/api/v1/projects/{project}/dependencies/audits/{id}"] = oaMap{
		"get": oaMap{
			"tags":       []string{"Projects"},
			"summary":    "Get a dependency OSV audit operation and normalized findings",
			"security":   sec,
			"parameters": []oaMap{projParam, auditParam},
			"responses": oaMap{
				"200": oaMap{"description": "Audit status, coverage, exclusions and findings.", "content": oaJSON(obj)},
				"404": oaProblem("Audit not found for this project."),
			},
		},
	}
	p["/api/v1/projects/{project}/dependencies/evidence"] = oaMap{
		"post": oaMap{
			"tags":        []string{"Projects"},
			"summary":     "Submit revision-bound AGENT_REPORTED dependency resolution evidence",
			"description": "Validates and stores Go selected module list + module graph or Cargo metadata evidence bound to an exact committed revision and tree digest. Metadata-only; never mutates source, never executes commands, never elevates assurance to TRUSTED_VERIFIED.",
			"security":    sec,
			"parameters":  []oaMap{projParam},
			"requestBody": oaMap{
				"required": true,
				"content": oaJSON(oaMap{"type": "object", "required": []string{"revision", "treeDigest", "manifestPath", "ecosystem", "collector", "command"}, "properties": oaMap{
					"schemaVersion": oaMap{"type": "string"},
					"revision":      oaMap{"type": "integer"},
					"treeDigest":    oaMap{"type": "string"},
					"manifestPath":  oaMap{"type": "string", "description": "Canonical project-relative go.mod or Cargo.toml path."},
					"ecosystem":     oaMap{"type": "string", "enum": []string{"go", "cargo"}},
					"collector":     oaMap{"type": "object"},
					"command":       oaMap{"type": "object", "description": "Informational command label and arguments; never executed."},
					"configuration": oaMap{"type": "object", "additionalProperties": true},
					"go":            oaMap{"type": "object"},
					"cargo":         oaMap{"type": "object"},
				}}),
			},
			"responses": oaMap{
				"201": oaMap{"description": "Stored evidence summary with AGENT_REPORTED assurance.", "content": oaJSON(obj)},
				"409": oaProblem("Stale evidence: revision or tree digest mismatch."),
				"413": oaProblem("Evidence request exceeds the 4 MiB limit."),
				"422": oaProblem("Invalid evidence envelope or structural data."),
			},
		},
	}
	p["/api/v1/projects/{project}/dependencies/overrides"] = oaMap{
		"put": oaMap{
			"tags":        []string{"Projects"},
			"summary":     "Update Low-Code dependency version overrides",
			"description": "Low-Code only. High-Code projects are rejected with highcode_use_changeset because canonical manifest and lockfile edits must use an OCC source changeset.",
			"security":    sec,
			"parameters":  []oaMap{projParam},
			"requestBody": oaMap{"required": true, "content": oaJSON(obj)},
			"responses":   oaMap{"200": oaMap{"description": "Updated Low-Code dependency report and overrides.", "content": oaJSON(obj)}, "403": oaProblem("High-Code projects must use source changesets.")},
		},
	}
	return p
}
