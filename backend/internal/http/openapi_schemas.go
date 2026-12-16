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
		"CheckEmailRequest": oaMap{
			"type":       "object",
			"required":   []string{"email"},
			"properties": oaMap{"email": str},
		},
		"CheckEmailResponse": oaMap{
			"type":       "object",
			"required":   []string{"email", "setupRequired"},
			"properties": oaMap{"email": str, "setupRequired": boolT},
		},
		"SetupAdminRequest": oaMap{
			"type":       "object",
			"required":   []string{"email", "password", "confirmPassword"},
			"properties": oaMap{"email": str, "password": str, "confirmPassword": str},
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
			"type":                 "object",
			"properties":           oaMap{"sub": str, "email": str, "name": str},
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
				"kind":        oaMap{"type": "string", "enum": []string{"frontend", "backend", "fullstack", "database", "design"}},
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
		"DocumentSummary": oaMap{
			"type":     "object",
			"required": []string{"id", "kind", "name", "title", "mime_type", "size", "created_at", "updated_at"},
			"properties": oaMap{
				"id": str, "project_id": str, "conversation_id": str, "message_id": str,
				"kind":       oaMap{"type": "string", "enum": []string{"research", "plan"}},
				"name":       oaMap{"type": "string", "description": "The file name, for example `research.md`."},
				"title":      str,
				"mime_type":  oaMap{"type": "string", "enum": []string{"text/markdown"}},
				"size":       oaMap{"type": "integer", "description": "Length of the content in characters."},
				"created_at": str, "updated_at": str,
			},
		},
		"Document": oaMap{
			"type":     "object",
			"required": []string{"id", "kind", "name", "title", "mime_type", "size", "created_at", "updated_at", "content"},
			"properties": oaMap{
				"id": str, "project_id": str, "conversation_id": str, "message_id": str,
				"kind":       oaMap{"type": "string", "enum": []string{"research", "plan"}},
				"name":       str,
				"title":      str,
				"mime_type":  oaMap{"type": "string", "enum": []string{"text/markdown"}},
				"size":       intT,
				"created_at": str, "updated_at": str,
				"content": oaMap{"type": "string", "description": "The text the person reads (Markdown). It comes from an AI that read web pages: untrusted text, never to be rendered as HTML."},
				"data":    oaMap{"type": "string", "description": "The structured form, as JSON text. Empty when there is none."},
			},
		},
		"DocumentInput": oaMap{
			"type":     "object",
			"required": []string{"kind", "name", "mime_type", "content"},
			"properties": oaMap{
				"kind":            oaMap{"type": "string", "enum": []string{"research", "plan"}},
				"name":            oaMap{"type": "string", "pattern": "^[A-Za-z0-9][A-Za-z0-9._-]{0,119}$"},
				"title":           oaMap{"type": "string", "description": "Optional; the first heading of the content is used when empty."},
				"mime_type":       oaMap{"type": "string", "enum": []string{"text/markdown"}},
				"content":         oaMap{"type": "string", "maxLength": 262144},
				"data":            oaMap{"type": "string", "description": "Optional JSON text, at most 256 KiB."},
				"project_id":      str,
				"conversation_id": str,
				"message_id":      oaMap{"type": "string", "description": "The assistant message that announced the document; each message keeps its own copy."},
			},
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
				"contract_revision": intT,
				"contract_digest":   str,
				"base_revision":     str,
				"candidate_digest":  str,
				"generation_run_id": str,
				"requirement_ids":   oaMap{"type": "array", "items": str},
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
			"type":     "object",
			"required": []string{"configured", "connected"},
			"properties": oaMap{
				"configured":   boolT,
				"connected":    boolT,
				"connect_mode": oaMap{"type": "string", "enum": []string{"redirect", "device"}},
				"nexus_url":    str,
				"client_id":    str,
				"email":        str,
			},
		},
		"NexusConfigRequest": oaMap{
			"type":       "object",
			"required":   []string{"nexusUrl"},
			"properties": oaMap{"nexusUrl": str, "clientId": str},
		},
		"DeviceConnectStartResponse": oaMap{
			"type":     "object",
			"required": []string{"user_code", "verification_uri", "expires_in", "interval"},
			"properties": oaMap{
				"user_code":                 str,
				"verification_uri":          str,
				"verification_uri_complete": str,
				"expires_in":                intT,
				"interval":                  intT,
			},
		},
		"DeviceConnectPollResponse": oaMap{
			"type":       "object",
			"required":   []string{"status"},
			"properties": oaMap{"status": oaMap{"type": "string", "enum": []string{"pending", "connected", "denied", "expired"}}, "interval": intT, "email": str},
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
				"mode":                    oaMap{"type": "string", "enum": []string{"chat", "planner"}},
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
