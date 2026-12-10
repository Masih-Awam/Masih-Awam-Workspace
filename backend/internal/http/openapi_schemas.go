package httpapi

func openapiSchemas() map[string]any {
	str := oaMap{"type": "string"}
	strNull := oaMap{"type": []string{"string", "null"}}
	boolT := oaMap{"type": "boolean"}
	intT := oaMap{"type": "integer"}
	anyObj := oaMap{"type": "object", "additionalProperties": true}

	return oaMap{
		"ValidationError": oaMap{
			"type":     "object",
			"required": []string{"pointer", "detail"},
			"properties": oaMap{
				"pointer": oaMap{"type": "string", "description": "RFC 6901 JSON Pointer to the rejected field."},
				"detail":  str,
				"code":    str,
			},
		},
		"ProblemDetails": oaMap{
			"type":        "object",
			"description": "RFC 9457 Problem Details, with W3C Trace Context and optional §3.2 extension members (`stack`, `planFingerprint`, `reasons`, `message`, etc.).",
			"required":    []string{"type", "title", "status", "detail", "instance", "code", "error", "timestamp"},
			"properties": oaMap{
				"type":      str,
				"title":     str,
				"status":    intT,
				"detail":    str,
				"instance":  str,
				"code":      str,
				"error":     str,
				"traceId":   str,
				"requestId": str,
				"timestamp": str,
				"errors":    oaMap{"type": "array", "items": oaRef("ValidationError")},
			},
			"additionalProperties": true,
		},
		"LoginRequest": oaMap{
			"type":       "object",
			"required":   []string{"email", "password"},
			"properties": oaMap{"email": str, "password": str},
		},
		"Me": oaMap{
			"type":       "object",
			"required":   []string{"id", "email", "name"},
			"properties": oaMap{"id": str, "email": str, "name": str},
		},
		"OIDCDiscovery": oaMap{
			"type": "object",
			"properties": oaMap{
				"issuer":                                str,
				"authorization_endpoint":                str,
				"token_endpoint":                        str,
				"userinfo_endpoint":                     str,
				"jwks_uri":                              str,
				"end_session_endpoint":                  str,
				"response_types_supported":              oaMap{"type": "array", "items": str},
				"subject_types_supported":               oaMap{"type": "array", "items": str},
				"id_token_signing_alg_values_supported": oaMap{"type": "array", "items": str},
			},
			"additionalProperties": true,
		},
		"JWKS": oaMap{
			"type":       "object",
			"required":   []string{"keys"},
			"properties": oaMap{"keys": oaMap{"type": "array", "items": anyObj}},
		},
		"OIDCTokenResponse": oaMap{
			"type": "object",
			"properties": oaMap{
				"access_token":  str,
				"token_type":    str,
				"expires_in":    intT,
				"id_token":      str,
				"refresh_token": str,
				"scope":         str,
			},
			"additionalProperties": true,
		},
		"OIDCUserInfo": oaMap{
			"type":       "object",
			"properties": oaMap{"sub": str, "email": str, "name": str},
			"additionalProperties": true,
		},
		"CryptoRequest": oaMap{
			"type":     "object",
			"required": []string{"operation"},
			"properties": oaMap{
				"operation": oaMap{"type": "string", "enum": []string{"hashPassword", "verifyPassword", "generateToken", "hashToken", "signJwt", "verifyJwt"}},
				"algorithm": str,
				"input":     str,
				"hash":      str,
				"bytes":     intT,
				"payload":   anyObj,
				"secret":    str,
				"expiresIn": intT,
			},
		},
		"CryptoResponse": oaMap{
			"type":                 "object",
			"required":             []string{"ok"},
			"properties":           oaMap{"ok": boolT, "hash": str, "valid": boolT, "token": str, "payload": anyObj, "message": str},
			"additionalProperties": true,
		},
		"ConnectorItem": oaMap{
			"type": "object",
			"properties": oaMap{
				"engine":  str,
				"name":    str,
				"status":  str,
				"bundled": str,
			},
			"additionalProperties": true,
		},
		"ToolchainItem": oaMap{
			"type":                 "object",
			"properties":           oaMap{"stack": str, "name": str, "installed": boolT, "version": str},
			"additionalProperties": true,
		},
		"ToolchainReadiness": oaMap{
			"type":                 "object",
			"properties":           oaMap{"ready": boolT, "toolchains": oaMap{"type": "array", "items": oaRef("ToolchainItem")}},
			"additionalProperties": true,
		},
		"DBTestRequest": oaMap{
			"type":       "object",
			"required":   []string{"engine"},
			"properties": oaMap{"engine": str, "dsn": str, "host": str, "port": intT, "database": str, "username": str, "password": str, "sslMode": str},
		},
		"DBTestResult": oaMap{
			"type":       "object",
			"required":   []string{"ok"},
			"properties": oaMap{"ok": boolT, "message": str, "schemas": oaMap{"type": "array", "items": str}},
		},
		"ProjectSummary": oaMap{
			"type":       "object",
			"required":   []string{"id", "name", "kind"},
			"properties": oaMap{"id": str, "name": str, "description": str, "kind": str, "stackId": str, "frameworkId": str, "colorId": str, "updatedAt": intT, "revision": str},
		},
		"ProjectDocument": oaMap{
			"type":     "object",
			"required": []string{"id", "name", "kind", "elements"},
			"properties": oaMap{
				"id":          str,
				"name":        str,
				"description": str,
				"kind":        oaMap{"type": "string", "enum": []string{"frontend", "backend", "fullstack", "uiux"}},
				"stackId":     str,
				"frameworkId": str,
				"colorId":     str,
				"updatedAt":   intT,
				"revision":    str,
				"elements":    oaMap{"type": "array", "items": anyObj},
			},
			"additionalProperties": true,
		},
		"ProjectRevision": oaMap{
			"type":       "object",
			"required":   []string{"projectId", "revision"},
			"properties": oaMap{"projectId": str, "revision": str},
		},
		"AssetUploadResult": oaMap{
			"type":       "object",
			"required":   []string{"file", "url"},
			"properties": oaMap{"file": str, "url": str, "size": intT, "contentType": str},
		},
		"MigrationRecord": oaMap{
			"type":                 "object",
			"properties":           oaMap{"id": str, "version": intT, "summary": str, "appliedAt": str, "rolledBack": boolT},
			"additionalProperties": true,
		},
		"PublishResult": oaMap{
			"type":                 "object",
			"properties":           oaMap{"ok": boolT, "message": str, "migration": oaRef("MigrationRecord"), "runtime": oaRef("RuntimeStatus")},
			"additionalProperties": true,
		},
		"ConnectionConfig": oaMap{
			"type":                 "object",
			"properties":           oaMap{"engine": str, "host": str, "port": intT, "database": str, "username": str, "sslMode": str, "configured": boolT},
			"additionalProperties": true,
		},
		"DataOperationRequest": oaMap{
			"type":                 "object",
			"required":             []string{"action"},
			"properties":           oaMap{"action": str, "table": str, "schema": str, "limit": intT, "offset": intT, "row": anyObj, "where": anyObj},
			"additionalProperties": true,
		},
		"QueryRequest": oaMap{
			"type":       "object",
			"required":   []string{"sql"},
			"properties": oaMap{"sql": str, "limit": intT},
		},
		"QueryResult": oaMap{
			"type":                 "object",
			"properties":           oaMap{"columns": oaMap{"type": "array", "items": str}, "rows": oaMap{"type": "array", "items": anyObj}, "rowCount": intT, "durationMs": intT},
			"additionalProperties": true,
		},
		"QueryHistoryItem": oaMap{
			"type":       "object",
			"properties": oaMap{"id": str, "sql": str, "ok": boolT, "durationMs": intT, "createdAt": str},
		},
		"VerifyStep": oaMap{
			"type":       "object",
			"properties": oaMap{"name": str, "ok": boolT, "durationMs": intT, "output": str},
		},
		"VerificationReceipt": oaMap{
			"type": "object",
			"properties": oaMap{
				"status":             str,
				"toolchainAvailable": boolT,
				"testsPassed":        boolT,
				"browserVerified":    boolT,
				"snapshotRevision":   str,
				"requirementResults": oaMap{"type": "object", "additionalProperties": str},
				"signature":          str,
			},
			"additionalProperties": true,
		},
		"CodegenRequest": oaMap{
			"type": "object",
			"properties": oaMap{
				"contract_revision":  intT,
				"contract_digest":    str,
				"base_revision":      str,
				"candidate_digest":   str,
				"generation_run_id":  str,
				"requirement_ids":    oaMap{"type": "array", "items": str},
			},
		},
		"CodegenArtifact": oaMap{
			"type": "object",
			"properties": oaMap{
				"ok":                   boolT,
				"generated":            boolT,
				"verified":             boolT,
				"verificationStatus":   str,
				"message":              str,
				"steps":                oaMap{"type": "array", "items": oaRef("VerifyStep")},
				"verification_receipt": oaRef("VerificationReceipt"),
			},
			"additionalProperties": true,
		},
		"TestRunRequest": oaMap{
			"type":                 "object",
			"properties":           oaMap{"suiteIds": oaMap{"type": "array", "items": str}},
			"additionalProperties": true,
		},
		"TestRunResult": oaMap{
			"type":                 "object",
			"properties":           oaMap{"ok": boolT, "passed": intT, "failed": intT, "steps": oaMap{"type": "array", "items": oaRef("VerifyStep")}, "verification_receipt": oaRef("VerificationReceipt")},
			"additionalProperties": true,
		},
		"RuntimeStatus": oaMap{
			"type":                 "object",
			"properties":           oaMap{"projectId": str, "running": boolT, "port": intT, "proxyUrl": str, "url": str, "error": str},
			"additionalProperties": true,
		},
		"RenderVideoRequest": oaMap{
			"type":       "object",
			"required":   []string{"format", "width", "height", "fps", "durationS"},
			"properties": oaMap{"format": oaMap{"type": "string", "enum": []string{"mp4", "webm-alpha"}}, "width": intT, "height": intT, "fps": intT, "durationS": oaMap{"type": "number"}, "html": str},
		},
		"AssistantCandidateRequest": oaMap{
			"type":                 "object",
			"required":             []string{"model"},
			"properties":           oaMap{"model": anyObj, "conversationId": str, "baseRevision": str, "candidateDigest": str, "approvalRevision": intT, "contractDigest": str, "catalogVersion": str},
			"additionalProperties": true,
		},
		"AssistantCandidate": oaMap{
			"type":                 "object",
			"properties":           oaMap{"id": str, "projectId": str, "model": anyObj, "baseRevision": str, "candidateDigest": str, "createdAt": str},
			"additionalProperties": true,
		},
		"TraceEventsRequest": oaMap{
			"type":     "object",
			"required": []string{"trace_id", "events"},
			"properties": oaMap{
				"trace_id": oaMap{"type": "string", "pattern": "^[0-9a-f]{32}$"},
				"events":   oaMap{"type": "array", "items": oaMap{"type": "object", "required": []string{"stage", "status"}, "properties": oaMap{"stage": str, "status": oaMap{"type": "string", "enum": []string{"ok", "warn", "error"}}, "code": str, "detail": str, "revision": str}}},
			},
		},
		"TraceEventsResponse": oaMap{
			"type": "object",
			"properties": oaMap{
				"trace_id": str,
				"events":   oaMap{"type": "array", "items": oaMap{"type": "object", "properties": oaMap{"seq": intT, "stage": str, "status": str, "code": str, "detail": str, "revision": str, "at": str}}},
			},
		},
		"AssistantStatus": oaMap{
			"type":       "object",
			"required":   []string{"configured", "connected"},
			"properties": oaMap{"configured": boolT, "connected": boolT, "email": str},
		},
		"ConversationView": oaMap{
			"type":       "object",
			"required":   []string{"id", "app", "title", "created_at", "updated_at"},
			"properties": oaMap{"id": str, "app": str, "title": str, "context": oaMap{"type": []string{"object", "null"}}, "created_at": str, "updated_at": str, "running": boolT},
		},
		"ConversationWithMessages": oaMap{
			"type":       "object",
			"required":   []string{"conversation", "messages"},
			"properties": oaMap{"conversation": oaRef("ConversationView"), "messages": oaMap{"type": "array", "items": anyObj}},
		},
		"SpecView": oaMap{
			"type":       "object",
			"required":   []string{"phase", "requirements", "design", "tasks", "approvable"},
			"properties": oaMap{"phase": str, "requirements": str, "design": str, "tasks": str, "history": oaMap{"type": "array", "items": anyObj}, "harness": oaMap{"type": []string{"object", "null"}}, "approvable": boolT, "approval_blocker": strNull, "updated_at": strNull},
		},
		"SpecUpdateRequest": oaMap{
			"type":       "object",
			"required":   []string{"phase", "content"},
			"properties": oaMap{"phase": oaMap{"type": "string", "enum": []string{"requirements", "design", "tasks"}}, "content": str},
		},
		"ChatMessageRequest": oaMap{
			"type": "object",
			"properties": oaMap{
				"conversation_id":         str,
				"content":                 str,
				"action":                  str,
				"mode":                    oaMap{"type": "string", "enum": []string{"chat", "uiux", "planner"}},
				"project_id":              str,
				"validation_issues":       oaMap{"type": "array", "items": str},
				"diagnostics_checked":     boolT,
				"continuation_checkpoint": anyObj,
				"verification_receipt":    oaRef("VerificationReceipt"),
				"reference_project_ids":   oaMap{"type": "array", "items": str},
				"attachments":             oaMap{"type": "array", "items": anyObj},
			},
		},
		"VerificationSubmitRequest": oaMap{
			"type":       "object",
			"required":   []string{"project_id", "snapshot_revision", "verification_receipt"},
			"properties": oaMap{"project_id": str, "snapshot_revision": str, "verification_receipt": oaRef("VerificationReceipt")},
		},
		"AssistantTrace": oaMap{
			"type":                 "object",
			"properties":           oaMap{"traceId": str, "turnId": str, "outcome": str, "failure": anyObj, "events": oaMap{"type": "array", "items": anyObj}},
			"additionalProperties": true,
		},
	}
}
