package httpapi

func openapiSchemas() map[string]any {
	str := oaMap{"type": "string"}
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
		"ChangePasswordRequest": oaMap{
			"type":       "object",
			"required":   []string{"currentPassword", "newPassword", "confirmPassword"},
			"properties": oaMap{"currentPassword": str, "newPassword": str, "confirmPassword": str},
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
				"engine": str, "name": str, "driver": str, "status": str, "bundled": str,
				"driverVersion": str, "installedVersion": str, "targetVersion": str, "source": str,
				"healthy": boolT, "state": str, "installable": boolT, "updatable": boolT, "repairable": boolT,
				"blockedReason": str, "errorCode": str,
			},
			"additionalProperties": true,
		},
		"ToolchainItem": oaMap{
			"type": "object",
			"properties": oaMap{
				"stack": str, "name": str, "installed": boolT, "version": str, "bundled": str,
				"installedVersion": str, "targetVersion": str, "source": str, "releaseTag": str,
				"healthy": boolT, "state": str, "installable": boolT, "updatable": boolT, "repairable": boolT,
				"blockedReason": str, "errorCode": str, "platformOs": str, "platformArch": str,
			},
			"additionalProperties": true,
		},
		"DependencyOperationRequest": oaMap{
			"type":     "object",
			"required": []string{"kind", "targetId", "action"},
			"properties": oaMap{
				"kind":     oaMap{"type": "string", "enum": []string{"connector", "toolchain"}},
				"targetId": oaMap{"type": "string"},
				"action":   oaMap{"type": "string", "enum": []string{"install", "update", "repair"}},
				"profiles": oaMap{"type": "array", "items": str},
			},
		},
		"DependencyOperation": oaMap{
			"type":     "object",
			"required": []string{"id", "kind", "targetId", "action", "status", "os", "arch", "createdAt", "updatedAt", "retryable", "latestSequence"},
			"properties": oaMap{
				"id": str, "kind": str, "targetId": str, "action": str, "status": str, "phase": str, "actorId": str,
				"requestedVersion": str, "resolvedVersion": str, "requestedProfiles": oaMap{"type": "array", "items": str},
				"resolvedProfiles": oaMap{"type": "array", "items": str}, "os": str, "arch": str,
				"createdAt": str, "startedAt": str, "updatedAt": str, "finishedAt": str,
				"bytesDone": intT, "bytesTotal": intT, "retryable": boolT, "latestSequence": intT,
				"previousOperationId": str, "logsTruncated": boolT,
				"error":  oaMap{"type": "object", "properties": oaMap{"code": str, "phase": str, "message": str, "remediation": str, "retryable": boolT}},
				"events": oaMap{"type": "array", "items": oaMap{"type": "object", "properties": oaMap{"sequence": intT, "timestamp": str, "phase": str, "level": str, "message": str}}},
			},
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
				"publishReady":         boolT,
				"stale":                boolT,
				"verificationStatus":   str,
				"artifactState":        str,
				"generationId":         str,
				"artifactDigest":       str,
				"coveragePercent":      oaMap{"type": "number"},
				"coverageWarning":      str,
				"message":              str,
				"steps":                oaMap{"type": "array", "items": oaRef("VerifyStep")},
				"checks":               oaMap{"type": "array", "items": anyObj},
				"snapshot":             anyObj,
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
	}
}
