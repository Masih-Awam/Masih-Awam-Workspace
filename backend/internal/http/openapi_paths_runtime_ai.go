package httpapi

const workspaceSSEExample = "event: start\n" +
	`data: {"type":"start","conversation":{"id":"11111111-1111-4111-8111-111111111111","app":"workspace","title":"New chat","context":null,"created_at":"2026-12-10T08:00:00.000Z","updated_at":"2026-12-10T08:00:00.000Z"},"message":{"id":"22222222-2222-4222-8222-222222222222","role":"user","content":"Hello","created_at":"2026-12-10T08:00:00.000Z"},"traceId":"0123456789abcdef0123456789abcdef"}` +
	"\n\nevent: delta\n" +
	`data: {"type":"delta","text":"Working on your project..."}` +
	"\n\nevent: done\n" +
	`data: {"type":"done","message":{"id":"33333333-3333-4333-8333-333333333333","role":"assistant","content":"Done.","created_at":"2026-12-10T08:00:01.000Z"},"traceId":"0123456789abcdef0123456789abcdef","outcome":"completed"}` +
	"\n\n"

func openapiPathsRuntimeAndAI() map[string]any {
	p := oaMap{}
	sec := oaSession()
	projParam := oaPathParam("project", "Project ID.")
	convParam := oaPathParam("id", "Conversation ID.")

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

	p["/api/v1/projects/{project}/assistant-candidate"] = oaMap{
		"put": oaMap{
			"tags":        []string{"Assistant"},
			"summary":     "Stage an assistant-generated candidate",
			"security":    sec,
			"parameters":  []oaMap{projParam},
			"requestBody": oaMap{"required": true, "content": oaJSON(oaRef("AssistantCandidateRequest"))},
			"responses":   oaMap{"200": oaMap{"description": "Staged candidate.", "content": oaJSON(oaRef("AssistantCandidate"))}, "409": oaProblem("Revision or contract mismatch.")},
		},
		"get": oaMap{
			"tags":       []string{"Assistant"},
			"summary":    "Read staged assistant candidate",
			"security":   sec,
			"parameters": []oaMap{projParam},
			"responses":  oaMap{"200": oaMap{"description": "Staged candidate.", "content": oaJSON(oaRef("AssistantCandidate"))}, "404": oaProblem("No staged candidate.")},
		},
	}
	p["/api/v1/projects/{project}/assistant-candidate/{id}"] = oaMap{
		"delete": oaMap{
			"tags":       []string{"Assistant"},
			"summary":    "Discard staged candidate",
			"security":   sec,
			"parameters": []oaMap{projParam, oaPathParam("id", "Candidate ID.")},
			"responses":  oaMap{"204": oaMap{"description": "Discarded."}},
		},
	}
	p["/api/v1/ai/trace-events"] = oaMap{
		"post": oaMap{
			"tags":        []string{"Assistant"},
			"summary":     "Persist Workspace-side assistant stage events",
			"security":    sec,
			"requestBody": oaMap{"required": true, "content": oaJSON(oaRef("TraceEventsRequest"))},
			"responses":   oaMap{"200": oaMap{"description": "Stored event count.", "content": oaJSON(oaMap{"type": "object", "properties": oaMap{"stored": oaMap{"type": "integer"}, "received": oaMap{"type": "integer"}}})}},
		},
	}
	p["/api/v1/ai/trace-events/{trace}"] = oaMap{
		"get": oaMap{
			"tags":       []string{"Assistant"},
			"summary":    "Read Workspace-side stage events for a trace",
			"security":   sec,
			"parameters": []oaMap{oaPathParam("trace", "32-character hex W3C trace ID.")},
			"responses":  oaMap{"200": oaMap{"description": "Trace events.", "content": oaJSON(oaRef("TraceEventsResponse"))}, "404": oaProblem("Trace not found.")},
		},
	}
	p["/api/v1/ai/status"] = oaMap{
		"get": oaMap{
			"tags":      []string{"Assistant"},
			"summary":   "Nexus assistant link status",
			"security":  sec,
			"responses": oaMap{"200": oaMap{"description": "Link status.", "content": oaJSON(oaRef("AssistantStatus"))}},
		},
	}
	p["/api/v1/ai/config"] = oaMap{
		"put": oaMap{
			"tags":        []string{"Assistant"},
			"summary":     "Configure Masih Awam Nexus SSO server URL",
			"security":    sec,
			"requestBody": oaMap{"required": true, "content": oaJSON(oaRef("NexusConfigRequest"))},
			"responses": oaMap{
				"200": oaMap{"description": "Updated link status.", "content": oaJSON(oaRef("AssistantStatus"))},
				"422": oaProblem("Invalid Nexus server URL or client ID."),
				"503": oaProblemRetry("Assistant storage not enabled."),
			},
		},
	}
	p["/api/v1/ai/design-systems/{id}/image"] = oaMap{
		"get": oaMap{
			"tags":        []string{"Assistant"},
			"summary":     "Sample image of a Design System style",
			"description": "The assistant offers a list of visual styles, each with a sample image kept by the assistant service. The browser asks this server, which fetches the image there and passes on a small PNG.",
			"security":    sec,
			"parameters":  []oaMap{oaPathParam("id", "The style id, lowercase letters, digits and hyphens, for example `enterprise-dense`.")},
			"responses": oaMap{
				"200": oaMap{"description": "The PNG image.", "content": oaMap{"image/png": oaMap{"schema": oaMap{"type": "string", "format": "binary"}}}},
				"404": oaProblem("No such style image."),
				"502": oaProblem("The assistant service did not give a usable image."),
				"503": oaProblemRetry("Assistant not configured."),
			},
		},
	}
	p["/api/v1/ai/connect"] = oaMap{
		"get": oaMap{
			"tags":      []string{"Assistant"},
			"summary":   "Start OIDC PKCE link to Nexus",
			"security":  sec,
			"responses": oaMap{"303": oaRedirect("Redirect to Nexus OIDC authorize endpoint."), "503": oaProblemRetry("Assistant not configured.")},
		},
	}
	p["/api/v1/ai/connect/device"] = oaMap{
		"post": oaMap{
			"tags":        []string{"Assistant"},
			"summary":     "Start RFC 8628 device authorization link to Nexus",
			"security":    sec,
			"requestBody": oaMap{"required": false, "content": oaJSON(oaMap{"type": "object"})},
			"responses":   oaMap{"200": oaMap{"description": "Device authorization prompt details.", "content": oaJSON(oaRef("DeviceConnectStartResponse"))}, "502": oaProblem("Assistant unavailable."), "503": oaProblemRetry("Assistant not configured.")},
		},
	}
	p["/api/v1/ai/connect/device/poll"] = oaMap{
		"post": oaMap{
			"tags":        []string{"Assistant"},
			"summary":     "Poll RFC 8628 device authorization completion",
			"security":    sec,
			"requestBody": oaMap{"required": false, "content": oaJSON(oaMap{"type": "object"})},
			"responses":   oaMap{"200": oaMap{"description": "Current device authorization status.", "content": oaJSON(oaRef("DeviceConnectPollResponse"))}, "409": oaProblem("Stale connection attempt."), "502": oaProblem("Link exchange failed."), "503": oaProblemRetry("Assistant not configured.")},
		},
	}
	p["/api/v1/ai/callback"] = oaMap{
		"get": oaMap{
			"tags":       []string{"Assistant"},
			"summary":    "Finish OIDC PKCE link to Nexus",
			"security":   sec,
			"parameters": []oaMap{oaQueryParam("code", "Authorization code.", false, oaMap{"type": "string"}), oaQueryParam("state", "CSRF state.", false, oaMap{"type": "string"})},
			"responses":  oaMap{"303": oaRedirect("Redirect back to Studio."), "502": oaProblem("Link exchange failed.")},
		},
	}
	p["/api/v1/ai/disconnect"] = oaMap{
		"post": oaMap{
			"tags":      []string{"Assistant"},
			"summary":   "Unlink Nexus account",
			"security":  sec,
			"responses": oaMap{"204": oaMap{"description": "Disconnected."}},
		},
	}
	p["/api/v1/ai/conversations"] = oaMap{
		"get": oaMap{
			"tags":      []string{"Assistant"},
			"summary":   "List assistant conversations",
			"security":  sec,
			"responses": oaMap{"200": oaMap{"description": "Conversations list.", "content": oaJSON(oaArrayRef("ConversationView"))}},
		},
	}
	p["/api/v1/ai/conversations/{id}"] = oaMap{
		"get": oaMap{
			"tags":       []string{"Assistant"},
			"summary":    "Read a conversation",
			"security":   sec,
			"parameters": []oaMap{convParam},
			"responses":  oaMap{"200": oaMap{"description": "Conversation and messages.", "content": oaJSON(oaRef("ConversationWithMessages"))}, "404": oaProblem("Not found.")},
		},
		"delete": oaMap{
			"tags":       []string{"Assistant"},
			"summary":    "Delete a conversation",
			"security":   sec,
			"parameters": []oaMap{convParam},
			"responses":  oaMap{"204": oaMap{"description": "Deleted."}},
		},
	}
	p["/api/v1/ai/conversations/{id}/stream"] = oaMap{
		"get": oaMap{
			"tags":       []string{"Assistant"},
			"summary":    "Attach to active SSE stream",
			"security":   sec,
			"parameters": []oaMap{convParam},
			"responses":  oaMap{"200": oaSSE("Active reply SSE stream.", workspaceSSEExample), "204": oaMap{"description": "No active run."}},
		},
	}
	p["/api/v1/ai/conversations/{id}/stop"] = oaMap{
		"post": oaMap{
			"tags":       []string{"Assistant"},
			"summary":    "Stop active assistant run",
			"security":   sec,
			"parameters": []oaMap{convParam},
			"responses":  oaMap{"204": oaMap{"description": "Stopped."}},
		},
	}
	p["/api/v1/ai/conversations/{id}/verification"] = oaMap{
		"post": oaMap{
			"tags":        []string{"Assistant"},
			"summary":     "Forward signed verification receipt to Nexus",
			"security":    sec,
			"parameters":  []oaMap{convParam},
			"requestBody": oaMap{"required": true, "content": oaJSON(oaRef("VerificationSubmitRequest"))},
			"responses":   oaMap{"201": oaMap{"description": "Updated harness state.", "content": oaJSON(oaMap{"type": "object", "additionalProperties": true})}},
		},
	}
	p["/api/v1/ai/conversations/{id}/spec"] = oaMap{
		"get": oaMap{
			"tags":       []string{"Assistant"},
			"summary":    "Read planner spec",
			"security":   sec,
			"parameters": []oaMap{convParam},
			"responses":  oaMap{"200": oaMap{"description": "Spec view.", "content": oaJSON(oaRef("SpecView"))}},
		},
		"put": oaMap{
			"tags":        []string{"Assistant"},
			"summary":     "Edit planner spec phase",
			"security":    sec,
			"parameters":  []oaMap{convParam},
			"requestBody": oaMap{"required": true, "content": oaJSON(oaRef("SpecUpdateRequest"))},
			"responses":   oaMap{"200": oaMap{"description": "Updated spec.", "content": oaJSON(oaRef("SpecView"))}},
		},
	}
	p["/api/v1/ai/conversations/{id}/spec/approve"] = oaMap{
		"post": oaMap{
			"tags":       []string{"Assistant"},
			"summary":    "Approve current planner spec phase",
			"security":   sec,
			"parameters": []oaMap{convParam},
			"responses":  oaMap{"200": oaMap{"description": "Spec after approval.", "content": oaJSON(oaRef("SpecView"))}},
		},
	}
	p["/api/v1/ai/traces/{traceId}"] = oaMap{
		"get": oaMap{
			"tags":       []string{"Assistant"},
			"summary":    "Read Nexus turn trace",
			"security":   sec,
			"parameters": []oaMap{oaPathParam("traceId", "32-character hex W3C trace ID.")},
			"responses":  oaMap{"200": oaMap{"description": "Redacted turn trace.", "content": oaJSON(oaRef("AssistantTrace"))}, "404": oaProblem("Trace not found.")},
		},
	}
	p["/api/v1/ai/messages"] = oaMap{
		"post": oaMap{
			"tags":        []string{"Assistant"},
			"summary":     "Send assistant message and stream SSE reply",
			"security":    sec,
			"requestBody": oaMap{"required": true, "content": oaJSON(oaRef("ChatMessageRequest"))},
			"responses":   oaMap{"200": oaSSE("Reply SSE stream.", workspaceSSEExample), "429": oaProblemRetry("Too many requests."), "502": oaProblem("Nexus error.")},
		},
	}

	return p
}
