package httpapi

func openapiPathsCore() map[string]any {
	p := oaMap{}
	sec := oaSession()
	projectETag := oaMap{"ETag": oaMap{"description": "Strong project revision token, such as `\"v3\"`.", "schema": oaMap{"type": "string"}}}
	ifMatch := oaMap{"name": "If-Match", "in": "header", "required": false, "description": "Optional strong ETag from a prior project response. A stale token rejects the save with 409.", "schema": oaMap{"type": "string"}}

	p["/healthz"] = oaMap{
		"get": oaMap{
			"tags":    []string{"System"},
			"summary": "Liveness probe",
			"responses": oaMap{
				"200": oaMap{
					"description": "Service is up. Also sets `X-Source-Version` and `X-Source-Revision`.",
					"headers":     oaMap{"X-Source-Version": oaMap{"description": "Release version or dev.", "schema": oaMap{"type": "string"}}, "X-Source-Revision": oaMap{"description": "Build commit revision.", "schema": oaMap{"type": "string"}}},
					"content":     oaMap{"text/plain": oaMap{"schema": oaMap{"type": "string", "example": "ok"}}},
				},
			},
		},
	}

	p["/.well-known/openid-configuration"] = oaMap{
		"get": oaMap{
			"tags":      []string{"OIDC"},
			"summary":   "OIDC Discovery",
			"responses": oaMap{"200": oaMap{"description": "OpenID Provider metadata.", "content": oaJSON(oaRef("OIDCDiscovery"))}},
		},
	}
	p["/oidc/jwks"] = oaMap{
		"get": oaMap{
			"tags":      []string{"OIDC"},
			"summary":   "JSON Web Key Set",
			"responses": oaMap{"200": oaMap{"description": "Public signing keys.", "content": oaJSON(oaRef("JWKS"))}},
		},
	}
	p["/oidc/authorize"] = oaMap{
		"get": oaMap{
			"tags":        []string{"OIDC"},
			"summary":     "OIDC authorization endpoint",
			"description": "Workspace downstream OIDC authorization endpoint; unauthenticated requests redirect to `/login?return_to=...` for Workspace device pairing.",
			"parameters": []oaMap{
				oaQueryParam("client_id", "Registered OIDC client id.", true, oaMap{"type": "string"}),
				oaQueryParam("redirect_uri", "Registered callback URI.", true, oaMap{"type": "string"}),
				oaQueryParam("response_type", "Must be `code`.", true, oaMap{"type": "string"}),
				oaQueryParam("scope", "Space-separated scopes.", false, oaMap{"type": "string"}),
				oaQueryParam("state", "Opaque CSRF state.", false, oaMap{"type": "string"}),
				oaQueryParam("code_challenge", "PKCE S256 challenge.", false, oaMap{"type": "string"}),
			},
			"responses": oaMap{"303": oaRedirect("Redirect to login or client callback."), "400": oaHTML("Invalid authorization request.")},
		},
	}
	p["/oidc/logout"] = oaMap{
		"get": oaMap{
			"tags":       []string{"OIDC"},
			"summary":    "OIDC end-session endpoint",
			"parameters": []oaMap{oaQueryParam("post_logout_redirect_uri", "Where to redirect after sign-out.", false, oaMap{"type": "string"})},
			"responses":  oaMap{"303": oaRedirect("Redirect after ending session."), "200": oaHTML("Signed out page.")},
		},
	}
	p["/oidc/token"] = oaMap{
		"post": oaMap{
			"tags":    []string{"OIDC"},
			"summary": "OIDC token endpoint",
			"requestBody": oaMap{
				"required": true,
				"content": oaMap{
					"application/x-www-form-urlencoded": oaMap{
						"schema": oaMap{
							"type":       "object",
							"required":   []string{"grant_type"},
							"properties": oaMap{"grant_type": oaMap{"type": "string"}, "code": oaMap{"type": "string"}, "redirect_uri": oaMap{"type": "string"}, "client_id": oaMap{"type": "string"}, "code_verifier": oaMap{"type": "string"}, "refresh_token": oaMap{"type": "string"}},
						},
					},
				},
			},
			"responses": oaMap{"200": oaMap{"description": "Token response.", "content": oaJSON(oaRef("OIDCTokenResponse"))}, "400": oaProblem("Invalid token request."), "429": oaProblemRetry("Too many requests.")},
		},
	}
	userinfoOp := oaMap{
		"tags":      []string{"OIDC"},
		"summary":   "OIDC UserInfo endpoint",
		"security":  []oaMap{{"bearerAuth": []string{"openid"}}},
		"responses": oaMap{"200": oaMap{"description": "User claims.", "content": oaJSON(oaRef("OIDCUserInfo"))}, "401": oaProblem("Invalid or missing bearer token.")},
	}
	p["/oidc/userinfo"] = oaMap{"get": userinfoOp, "post": userinfoOp}

	p["/api/v1/auth/status"] = oaMap{
		"get": oaMap{
			"tags":    []string{"Session"},
			"summary": "Single built-in Nexus device pairing availability",
			"responses": oaMap{
				"200": oaMap{
					"description": "Pairing status without secrets. available=false with httpsRequired=true is fail-closed guidance for non-loopback HTTP origins.",
					"content": oaJSON(oaMap{
						"type":     "object",
						"required": []string{"sso", "provider", "issuer", "configured", "authMethod", "available", "httpsRequired", "device"},
						"properties": oaMap{
							"sso":           oaMap{"type": "boolean"},
							"provider":      oaMap{"type": "string"},
							"issuer":        oaMap{"type": "string"},
							"configured":    oaMap{"type": "boolean"},
							"authMethod":    oaMap{"type": "string", "enum": []string{"device_authorization"}},
							"available":     oaMap{"type": "boolean"},
							"httpsRequired": oaMap{"type": "boolean"},
							"message":       oaMap{"type": "string"},
							"device": oaMap{"type": "object", "properties": oaMap{
								"startUrl":  oaMap{"type": "string"},
								"statusUrl": oaMap{"type": "string"},
								"cancelUrl": oaMap{"type": "string"},
								"available": oaMap{"type": "boolean"},
							}},
						},
					}),
				},
			},
		},
	}
	deviceStartBody := oaMap{"required": false, "content": oaJSON(oaMap{"type": "object", "properties": oaMap{"returnTo": oaMap{"type": "string"}, "desktop": oaMap{"type": "boolean"}}})}
	deviceTxBody := oaMap{"required": true, "content": oaJSON(oaMap{"type": "object", "required": []string{"transactionId"}, "properties": oaMap{"transactionId": oaMap{"type": "string"}}})}
	deviceStartSchema := oaMap{
		"type":     "object",
		"required": []string{"transactionId", "userCode", "verificationUri", "expiresAt", "expiresIn", "interval", "returnTo", "desktop"},
		"properties": oaMap{
			"transactionId":           oaMap{"type": "string"},
			"userCode":                oaMap{"type": "string"},
			"verificationUri":         oaMap{"type": "string"},
			"verificationUriComplete": oaMap{"type": "string"},
			"expiresAt":               oaMap{"type": "string", "format": "date-time"},
			"expiresIn":               oaMap{"type": "integer"},
			"interval":                oaMap{"type": "integer"},
			"returnTo":                oaMap{"type": "string"},
			"desktop":                 oaMap{"type": "boolean"},
		},
	}
	deviceStartResponse := oaMap{
		"200": oaMap{"description": "Public pairing material only (transaction id, user code, official verification link, expiry/interval). Secret device_code/tokens never appear.", "content": oaJSON(deviceStartSchema)},
		"400": oaProblem("Invalid return_to/request."),
		"403": oaProblem("Cross-origin or CSRF request refused."),
		"413": oaProblem("Request body too large."),
		"415": oaProblem("JSON content type required."),
		"428": oaProblem("Stable browser pairing credential initialized; retry sign-in with the returned HttpOnly cookie."),
		"429": oaProblemRetry("Pairing rate/concurrency limit reached."),
		"500": oaProblem("Internal error."),
		"503": oaProblemRetry("Provider unavailable or HTTPS required."),
	}
	p["/api/v1/auth/device/start"] = oaMap{"post": oaMap{"tags": []string{"Session"}, "summary": "Start explicit browser-bound Nexus device pairing", "requestBody": deviceStartBody, "responses": deviceStartResponse}}
	deviceStatusSchema := oaMap{
		"type": "object",
		"properties": oaMap{
			"status":     oaMap{"type": "string", "enum": []string{"pending", "complete", "denied", "expired", "error"}},
			"retryAfter": oaMap{"type": "integer"},
			"returnTo":   oaMap{"type": "string"},
			"error":      oaMap{"type": "string"},
			"desktop":    oaMap{"type": "boolean"},
		},
	}
	deviceStatusResponse := oaMap{
		"200": oaMap{"description": "Browser-bound state: pending (with retryAfter), complete (session cookie set once), denied, expired, or error. Status POST is same-origin JSON; no caching.", "content": oaJSON(deviceStatusSchema)},
		"400": oaProblem("Invalid transaction request."),
		"403": oaProblem("Transaction binding/desktop instance mismatch."),
		"413": oaProblem("Request body too large."),
		"415": oaProblem("JSON content type required."),
		"500": oaProblem("Internal error."),
		"503": oaProblemRetry("Provider unavailable or HTTPS required."),
	}
	p["/api/v1/auth/device/status"] = oaMap{"post": oaMap{"tags": []string{"Session"}, "summary": "Demand-driven, interval-enforced pairing status and one-time completion", "requestBody": deviceTxBody, "responses": deviceStatusResponse}}
	p["/api/v1/auth/device/complete"] = oaMap{"post": oaMap{"tags": []string{"Session"}, "summary": "Atomic completion alias for an approved browser/desktop-bound pairing", "requestBody": deviceTxBody, "responses": deviceStatusResponse}}
	p["/api/v1/auth/device/cancel"] = oaMap{"post": oaMap{"tags": []string{"Session"}, "summary": "Cancel a browser/desktop-bound pairing transaction", "requestBody": deviceTxBody, "responses": oaMap{"200": oaMap{"description": "Pairing canceled.", "content": oaJSON(oaMap{"type": "object", "properties": oaMap{"status": oaMap{"type": "string"}}})}, "400": oaProblem("Invalid transaction request."), "403": oaProblem("Transaction binding/desktop instance mismatch."), "413": oaProblem("Request body too large."), "415": oaProblem("JSON content type required."), "500": oaProblem("Internal error.")}}}
	logoutOp := oaMap{
		"tags":        []string{"Session"},
		"summary":     "Sign out locally, cancel outstanding pairings, and clear session/desktop cookies",
		"security":    sec,
		"requestBody": oaMap{"required": false, "content": oaJSON(oaMap{"type": "object"})},
		"responses":   oaMap{"200": oaMap{"description": "Local logout completed without any upstream end-session redirect.", "content": oaJSON(oaMap{"type": "object", "properties": oaMap{"ok": oaMap{"type": "boolean"}, "desktop": oaMap{"type": "boolean"}}})}},
	}
	p["/api/v1/auth/logout"] = oaMap{"post": logoutOp}
	p["/api/v1/logout"] = oaMap{"post": logoutOp}
	retiredRedirect := oaMap{"303": oaRedirect("/login?auth_error=retired_flow")}
	retiredPostBody := oaMap{"required": false, "content": oaJSON(oaMap{"type": "object"})}
	retiredPostResponses := oaMap{
		"303": oaRedirect("/login?auth_error=retired_flow"),
		"400": oaProblem("Invalid request."),
		"403": oaProblem("Cross-origin or CSRF request refused."),
		"413": oaProblem("Request body too large."),
		"415": oaProblem("JSON content type required."),
		"500": oaProblem("Internal error."),
	}
	p["/api/v1/auth/login"] = oaMap{"get": oaMap{"tags": []string{"Session"}, "summary": "Retired legacy login entry; navigates to the single device pairing UI", "responses": retiredRedirect}}
	p["/api/v1/auth/callback"] = oaMap{"get": oaMap{"tags": []string{"Session"}, "summary": "Retired legacy OAuth callback; never accepts codes and navigates to the pairing UI", "responses": retiredRedirect}}
	p["/api/v1/auth/desktop/start"] = oaMap{"post": oaMap{"tags": []string{"Session"}, "summary": "Retired legacy desktop handoff start; navigates to the pairing UI", "requestBody": retiredPostBody, "responses": retiredPostResponses}}
	p["/api/v1/auth/desktop/authorize"] = oaMap{"get": oaMap{"tags": []string{"Session"}, "summary": "Retired legacy desktop browser handoff; navigates to the pairing UI", "responses": retiredRedirect}}
	p["/api/v1/auth/desktop/status"] = oaMap{"post": oaMap{"tags": []string{"Session"}, "summary": "Retired legacy desktop status route", "requestBody": retiredPostBody, "responses": retiredPostResponses}}
	p["/api/v1/auth/desktop/cancel"] = oaMap{"post": oaMap{"tags": []string{"Session"}, "summary": "Retired legacy desktop cancel route", "requestBody": retiredPostBody, "responses": retiredPostResponses}}
	p["/api/v1/desktop/bootstrap"] = oaMap{"get": oaMap{"tags": []string{"Session"}, "summary": "Inert same-origin desktop bootstrap page loaded before native WebView policy installation", "responses": oaMap{"200": oaHTML("Static inert HTML bootstrap page with no scripts, remote code, or privileged bridge.")}}}
	meOp := oaMap{
		"tags":      []string{"Session"},
		"summary":   "Current signed-in user",
		"security":  sec,
		"responses": oaMap{"200": oaMap{"description": "Account profile.", "content": oaJSON(oaRef("Me"))}, "401": oaProblem("Not signed in.")},
	}
	p["/api/v1/auth/me"] = oaMap{"get": meOp}
	p["/api/v1/me"] = oaMap{"get": meOp}
	p["/api/v1/governance/policy"] = oaMap{
		"get": oaMap{
			"tags":      []string{"Session"},
			"summary":   "Get active Workspace engineering constitution and standards applicability policy",
			"responses": oaMap{"200": oaMap{"description": "Governance policy summary.", "content": oaJSON(oaMap{"type": "object"})}},
		},
	}
	p["/api/v1/governance/research/fetch"] = oaMap{
		"post": oaMap{
			"tags":        []string{"Session"},
			"summary":     "Perform SSRF-hardened public-web research retrieval for REST agent flows",
			"security":    sec,
			"requestBody": oaMap{"required": true, "content": oaJSON(oaMap{"type": "object", "required": []string{"taskId", "url"}, "properties": oaMap{"taskId": oaMap{"type": "string"}, "url": oaMap{"type": "string"}}})},
			"responses":   oaMap{"200": oaMap{"description": "Retrieval record.", "content": oaJSON(oaMap{"type": "object"})}, "401": oaProblem("Not signed in."), "422": oaProblem("SSRF blocked.")},
		},
	}
	p["/api/v1/governance/research/evidence"] = oaMap{
		"post": oaMap{
			"tags":        []string{"Session"},
			"summary":     "Register server-verified research evidence bound to task, mode, and revision",
			"security":    sec,
			"requestBody": oaMap{"required": true, "content": oaJSON(oaMap{"type": "object", "required": []string{"taskId", "authoringMode", "retrievalIds", "versionSection", "relevance", "decisionSummary"}})},
			"responses":   oaMap{"201": oaMap{"description": "Registered evidence.", "content": oaJSON(oaMap{"type": "object"})}, "401": oaProblem("Not signed in."), "422": oaProblem("Invalid evidence.")},
		},
	}
	p["/api/v1/skills"] = oaMap{
		"get": oaMap{
			"tags":      []string{"Session"},
			"summary":   "List built-in Agent Skills and their HTTP URLs",
			"responses": oaMap{"200": oaMap{"description": "Agent Skills manifest.", "content": oaJSON(oaMap{"type": "object"})}},
		},
	}
	p["/api/v1/skills/installer.mjs"] = oaMap{
		"get": oaMap{
			"tags":      []string{"Session"},
			"summary":   "Download the cross-platform safe Agent Skills installer script",
			"responses": oaMap{"200": oaMap{"description": "Node.js installer script.", "content": oaMap{"text/javascript": oaMap{"schema": oaMap{"type": "string"}}}}},
		},
	}
	p["/api/v1/skills/bundle.tar.gz"] = oaMap{
		"get": oaMap{
			"tags":      []string{"Session"},
			"summary":   "Download tar.gz bundle of all built-in Agent Skills",
			"responses": oaMap{"200": oaMap{"description": "Gzip-compressed tar archive of skills.", "content": oaMap{"application/gzip": oaMap{"schema": oaMap{"type": "string", "format": "binary"}}}}},
		},
	}
	p["/api/v1/skills/{proxyPath}"] = oaMap{
		"get": oaMap{
			"tags":       []string{"Session"},
			"summary":    "Read an individual built-in Agent Skill file",
			"parameters": []oaMap{oaPathParam("proxyPath", "Relative path inside the skills bundle.")},
			"responses":  oaMap{"200": oaMap{"description": "Skill file content.", "content": oaMap{"text/markdown": oaMap{"schema": oaMap{"type": "string"}}}}, "400": oaProblem("Invalid skill path."), "404": oaProblem("Skill file not found.")},
		},
	}

	p["/api/v1/crypto"] = oaMap{
		"post": oaMap{
			"tags":        []string{"Crypto"},
			"summary":     "Run server-side crypto helper",
			"security":    sec,
			"requestBody": oaMap{"required": true, "content": oaJSON(oaRef("CryptoRequest"))},
			"responses":   oaMap{"200": oaMap{"description": "Crypto result.", "content": oaJSON(oaRef("CryptoResponse"))}, "400": oaProblem("Invalid input."), "401": oaProblem("Not signed in."), "500": oaProblem("Internal error.")},
		},
	}

	p["/api/v1/connectors"] = oaMap{
		"get": oaMap{
			"tags":      []string{"Sandbox"},
			"summary":   "List database connectors",
			"security":  sec,
			"responses": oaMap{"200": oaMap{"description": "Connectors list.", "content": oaJSON(oaArrayRef("ConnectorItem"))}, "401": oaProblem("Not signed in.")},
		},
	}
	p["/api/v1/connectors/{engine}/install"] = oaMap{
		"post": oaMap{
			"tags":       []string{"Sandbox"},
			"summary":    "Install a database connector",
			"security":   sec,
			"parameters": []oaMap{oaPathParam("engine", "Database engine (`postgres`, `mysql`, `mariadb`, `sqlite`).")},
			"responses":  oaMap{"200": oaMap{"description": "Updated connector state.", "content": oaJSON(oaRef("ConnectorItem"))}, "401": oaProblem("Not signed in."), "502": oaProblem("Download failed.")},
		},
	}
	p["/api/v1/connectors/{engine}/skip"] = oaMap{
		"post": oaMap{
			"tags":       []string{"Sandbox"},
			"summary":    "Skip optional connector install",
			"security":   sec,
			"parameters": []oaMap{oaPathParam("engine", "Database engine.")},
			"responses":  oaMap{"204": oaMap{"description": "Skipped."}, "401": oaProblem("Not signed in.")},
		},
	}
	p["/api/v1/preview/motion"] = oaMap{
		"get": oaMap{
			"tags":        []string{"Projects"},
			"summary":     "The sandboxed frame of the motion preview",
			"description": "A static page the Studio draws a screen's motion in. It runs in an opaque origin (CSP sandbox), can load only Three.js and GSAP from the pinned CDN, can fetch nothing, and holds no project data: the Studio sends the screen to it by postMessage.",
			"responses":   oaMap{"200": oaMap{"description": "HTML document.", "content": oaMap{"text/html": oaMap{"schema": oaMap{"type": "string"}}}}},
		},
	}
	p["/api/v1/toolchains"] = oaMap{
		"get": oaMap{
			"tags":      []string{"Sandbox"},
			"summary":   "List build toolchains",
			"security":  sec,
			"responses": oaMap{"200": oaMap{"description": "Toolchains list.", "content": oaJSON(oaArrayRef("ToolchainItem"))}, "401": oaProblem("Not signed in.")},
		},
	}
	p["/api/v1/toolchains/{stack}/install"] = oaMap{
		"post": oaMap{
			"tags":       []string{"Sandbox"},
			"summary":    "Install a build toolchain",
			"security":   sec,
			"parameters": []oaMap{oaPathParam("stack", "Toolchain stack (`nodejs`, `video`).")},
			"responses":  oaMap{"200": oaMap{"description": "Toolchain status.", "content": oaJSON(oaRef("ToolchainItem"))}, "401": oaProblem("Not signed in."), "502": oaProblem("Install failed.")},
		},
	}
	p["/api/v1/dependencies/operations"] = oaMap{
		"get": oaMap{
			"tags":     []string{"Sandbox"},
			"summary":  "List recent dependency operations private to the signed-in actor",
			"security": sec,
			"parameters": []oaMap{
				oaQueryParam("kind", "Filter by connector or toolchain.", false, oaMap{"type": "string", "enum": []string{"connector", "toolchain"}}),
				oaQueryParam("targetId", "Filter by catalog item id.", false, oaMap{"type": "string"}),
				oaQueryParam("limit", "Bounded number of operations to return (default 20, max 50).", false, oaMap{"type": "integer", "minimum": 1, "maximum": 50}),
			},
			"responses": oaMap{
				"200": oaMap{"description": "Recent operation summaries owned by the signed-in actor, newest first; dependency inventory remains shared.", "content": oaJSON(oaArrayRef("DependencyOperation"))},
				"401": oaProblem("Not signed in."),
				"500": oaProblem("Internal error."),
			},
		},
		"post": oaMap{
			"tags":        []string{"Sandbox"},
			"summary":     "Start an asynchronous dependency install, update or repair operation",
			"security":    sec,
			"requestBody": oaMap{"required": true, "content": oaJSON(oaRef("DependencyOperationRequest"))},
			"responses": oaMap{
				"202": oaMap{"description": "Operation accepted or deduplicated; poll the status URL.", "headers": oaMap{"Location": oaMap{"description": "Operation status URL.", "schema": oaMap{"type": "string"}}}, "content": oaJSON(oaRef("DependencyOperation"))},
				"400": oaProblem("Invalid dependency operation request."),
				"401": oaProblem("Not signed in."),
				"403": oaProblem("Cross-origin request refused."),
				"404": oaProblem("Unknown catalog item."),
				"409": oaProblem("Conflicting operation or unavailable action."),
				"413": oaProblem("Request body too large."),
				"415": oaProblem("JSON required."),
				"422": oaProblem("Blocked by platform, prerequisite or trust policy."),
				"429": oaProblemRetry("Too many requests."),
				"500": oaProblem("Internal error."),
				"502": oaProblem("Dependency operation failed."),
				"503": oaProblemRetry("Sandbox unavailable."),
			},
		},
	}
	p["/api/v1/dependencies/operations/{id}"] = oaMap{
		"get": oaMap{
			"tags":     []string{"Sandbox"},
			"summary":  "Get actor-owned dependency operation status and incremental bounded events",
			"security": sec,
			"parameters": []oaMap{
				oaPathParam("id", "Opaque dependency operation ID."),
				oaQueryParam("after", "Return only events with sequence greater than this cursor.", false, oaMap{"type": "integer", "minimum": 0}),
			},
			"responses": oaMap{
				"200": oaMap{"description": "Operation state, latest sequence and incremental events.", "content": oaJSON(oaRef("DependencyOperation"))},
				"400": oaProblem("Invalid sequence cursor."),
				"401": oaProblem("Not signed in."),
				"404": oaProblem("Operation not found or owned by another actor."),
				"500": oaProblem("Internal error."),
			},
		},
	}
	p["/api/v1/dependencies/operations/{id}/retry"] = oaMap{
		"post": oaMap{
			"tags":        []string{"Sandbox"},
			"summary":     "Retry an actor-owned retryable dependency operation with the same normalized target/action/profiles",
			"security":    sec,
			"parameters":  []oaMap{oaPathParam("id", "Opaque dependency operation ID to retry.")},
			"requestBody": oaMap{"required": false, "content": oaJSON(oaMap{"type": "object"})},
			"responses": oaMap{
				"202": oaMap{"description": "Linked retry operation accepted.", "headers": oaMap{"Location": oaMap{"description": "New operation status URL.", "schema": oaMap{"type": "string"}}}, "content": oaJSON(oaRef("DependencyOperation"))},
				"401": oaProblem("Not signed in."),
				"403": oaProblem("Cross-origin request refused."),
				"404": oaProblem("Operation not found or owned by another actor."),
				"409": oaProblem("Operation is still active or not retryable."),
				"413": oaProblem("Request body too large."),
				"415": oaProblem("JSON required."),
				"422": oaProblem("Retry blocked by platform, prerequisite or trust policy."),
				"429": oaProblemRetry("Too many requests."),
				"500": oaProblem("Internal error."),
				"502": oaProblem("Dependency operation failed."),
				"503": oaProblemRetry("Sandbox unavailable."),
			},
		},
	}

	p["/api/v1/db/test"] = oaMap{
		"post": oaMap{
			"tags":        []string{"Sandbox"},
			"summary":     "Test a database connection",
			"security":    sec,
			"requestBody": oaMap{"required": true, "content": oaJSON(oaRef("DBTestRequest"))},
			"responses":   oaMap{"200": oaMap{"description": "Connection test result.", "content": oaJSON(oaRef("DBTestResult"))}, "401": oaProblem("Not signed in."), "503": oaProblemRetry("Sandbox unavailable.")},
		},
	}

	projParam := oaPathParam("project", "Project ID.")
	p["/api/v1/projects"] = oaMap{
		"get": oaMap{
			"tags":      []string{"Projects"},
			"summary":   "List projects",
			"security":  sec,
			"responses": oaMap{"200": oaMap{"description": "User's projects.", "content": oaJSON(oaArrayRef("ProjectSummary"))}, "401": oaProblem("Not signed in.")},
		},
		"post": oaMap{
			"tags":        []string{"Projects"},
			"summary":     "Create a project",
			"security":    sec,
			"requestBody": oaMap{"required": true, "content": oaJSON(oaRef("ProjectDocument"))},
			"responses": oaMap{
				"201": oaMap{"description": "Created project.", "headers": projectETag, "content": oaJSON(oaRef("ProjectDocument"))},
				"401": oaProblem("Not signed in."),
				"409": oaProblem("Project already exists."),
				"422": oaProblem("Project contains hard structural validation errors."),
			},
		},
	}
	p["/api/v1/projects/{project}"] = oaMap{
		"get": oaMap{
			"tags":       []string{"Projects"},
			"summary":    "Get a project",
			"security":   sec,
			"parameters": []oaMap{projParam},
			"responses":  oaMap{"200": oaMap{"description": "Full project document.", "headers": projectETag, "content": oaJSON(oaRef("ProjectDocument"))}, "404": oaProblem("Project not found.")},
		},
		"put": oaMap{
			"tags":        []string{"Projects"},
			"summary":     "Save a project",
			"security":    sec,
			"parameters":  []oaMap{projParam, ifMatch},
			"requestBody": oaMap{"required": true, "content": oaJSON(oaRef("ProjectDocument"))},
			"responses": oaMap{
				"200": oaMap{"description": "Saved project.", "headers": projectETag, "content": oaJSON(oaRef("ProjectDocument"))},
				"400": oaProblem("Malformed If-Match ETag."),
				"404": oaProblem("Project not found."),
				"409": oaProblem("Stale If-Match revision."),
				"422": oaProblem("Project contains hard structural validation errors."),
			},
		},
		"delete": oaMap{
			"tags":       []string{"Projects"},
			"summary":    "Delete a project",
			"security":   sec,
			"parameters": []oaMap{projParam},
			"responses":  oaMap{"204": oaMap{"description": "Deleted."}, "404": oaProblem("Project not found.")},
		},
	}
	lastEventIDHeader := oaMap{
		"name":        "Last-Event-ID",
		"in":          "header",
		"required":    false,
		"description": "Last received SSE event cursor (`<epoch>:<seq>`). An invalid cursor, old epoch, or gap emits a `resync_required` event with the authoritative head.",
		"schema":      oaMap{"type": "string"},
	}
	eventStreamSchema := oaMap{
		"type":        "object",
		"description": "Additive ProjectEvent payload. Frames include `id: <cursor>`, `event: <type>`, and `data: <json>`. Types: connected, project.updated, project.deleted, source.updated, resource.updated, catalog.updated, resync_required, heads.",
		"properties": oaMap{
			"type":         oaMap{"type": "string"},
			"projectId":    oaMap{"type": "string"},
			"version":      oaMap{"type": "integer"},
			"revision":     oaMap{"type": "integer"},
			"changedPaths": oaMap{"type": "array", "items": oaMap{"type": "string"}},
			"source":       oaMap{"type": "string"},
			"timestamp":    oaMap{"type": "string"},
			"cursor":       oaMap{"type": "string"},
			"epoch":        oaMap{"type": "string"},
			"resource":     oaMap{"type": "string"},
			"fingerprint":  oaMap{"type": "string"},
			"resources":    oaMap{"type": "object", "additionalProperties": oaMap{"type": "string"}},
			"treeDigest":   oaMap{"type": "string"},
			"generation":   oaMap{"type": "integer"},
			"reset":        oaMap{"type": "boolean"},
			"reason":       oaMap{"type": "string"},
		},
	}
	p["/api/v1/projects/{project}/events"] = oaMap{
		"get": oaMap{
			"tags":        []string{"Projects"},
			"summary":     "Subscribe to live project events (SSE)",
			"description": "Authorized project event stream. The connected frame carries the current model version, canonical source revision/tree digest, cursor, and epoch. Events are sent with `id: <cursor>`; a visible `heads` event refreshes the authoritative head at the heartbeat interval. Session and project access are revalidated while the stream is open.",
			"security":    sec,
			"parameters":  []oaMap{projParam, lastEventIDHeader},
			"responses": oaMap{
				"200": oaMap{"description": "Server-Sent Events stream of connected, project.updated, project.deleted, source.updated, resource.updated, resync_required, and heads events.", "content": oaMap{"text/event-stream": oaMap{"schema": eventStreamSchema}}},
				"400": oaProblem("Invalid project identifier."),
				"401": oaProblem("Not signed in."),
				"403": oaProblem("No access to this project."),
				"404": oaProblem("Project not found."),
				"500": oaProblem("Internal server error."),
			},
		},
	}
	p["/api/v1/projects/{project}/head"] = oaMap{
		"get": oaMap{
			"tags":        []string{"Projects"},
			"summary":     "Get authoritative project and canonical source head",
			"description": "Read-only lightweight authoritative head: current model version, committed canonical source revision/tree digest (0/empty for Low-Code or uninitialized source), independent resource fingerprints, and event cursor/epoch.",
			"security":    sec,
			"parameters":  []oaMap{projParam},
			"responses": oaMap{
				"200": oaMap{"description": "Current project head.", "content": oaJSON(oaMap{
					"type":     "object",
					"required": []string{"projectId", "version", "revision", "treeDigest", "cursor", "epoch"},
					"properties": oaMap{
						"projectId":  oaMap{"type": "string"},
						"version":    oaMap{"type": "integer"},
						"revision":   oaMap{"type": "integer"},
						"treeDigest": oaMap{"type": "string"},
						"resources":  oaMap{"type": "object", "additionalProperties": oaMap{"type": "string"}},
						"cursor":     oaMap{"type": "string"},
						"epoch":      oaMap{"type": "string"},
					},
				})},
				"400": oaProblem("Invalid project identifier."),
				"401": oaProblem("Not signed in."),
				"403": oaProblem("No access to this project."),
				"404": oaProblem("Project not found."),
				"500": oaProblem("Internal server error."),
			},
		},
	}
	p["/api/v1/catalog/events"] = oaMap{
		"get": oaMap{
			"tags":        []string{"Projects"},
			"summary":     "Subscribe to user-scoped catalog change events (SSE)",
			"description": "Authenticated catalog event stream. Emits connected, minimal catalog.updated, resync_required, and visible heads events without any project identifiers, plus `id: <cursor>` on each frame. Session auth is revalidated while the stream is open.",
			"security":    sec,
			"parameters":  []oaMap{lastEventIDHeader},
			"responses": oaMap{
				"200": oaMap{"description": "Server-Sent Events stream of connected, catalog.updated, resync_required, and heads events.", "content": oaMap{"text/event-stream": oaMap{"schema": eventStreamSchema}}},
				"401": oaProblem("Not signed in."),
				"500": oaProblem("Internal server error."),
			},
		},
	}
	p["/api/v1/mcp/token"] = oaMap{
		"get": oaMap{
			"tags":     []string{"MCP"},
			"summary":  "Get active 24h MCP Bearer token",
			"security": []oaMap{{"sessionCookie": []string{}}},
			"responses": oaMap{
				"200": oaMap{"description": "Active MCP Bearer token state.", "content": oaJSON(oaMap{"type": "object"})},
				"401": oaProblem("Authentication required."),
			},
		},
		"post": oaMap{
			"tags":        []string{"MCP"},
			"summary":     "Ensure active 24h MCP Bearer token",
			"security":    []oaMap{{"sessionCookie": []string{}}},
			"requestBody": oaMap{"required": true, "content": oaJSON(oaMap{"type": "object"})},
			"responses": oaMap{
				"200": oaMap{"description": "Active or newly minted 24h MCP Bearer token.", "content": oaJSON(oaMap{"type": "object"})},
				"401": oaProblem("Authentication required."),
			},
		},
	}
	p["/api/v1/mcp/token/revoke"] = oaMap{
		"post": oaMap{
			"tags":        []string{"MCP"},
			"summary":     "Revoke active MCP Bearer token",
			"security":    []oaMap{{"sessionCookie": []string{}}},
			"requestBody": oaMap{"required": true, "content": oaJSON(oaMap{"type": "object"})},
			"responses": oaMap{
				"200": oaMap{"description": "Revocation confirmation.", "content": oaJSON(oaMap{"type": "object"})},
				"401": oaProblem("Authentication required."),
			},
		},
	}
	p["/mcp"] = oaMap{
		"post": oaMap{
			"tags":        []string{"MCP"},
			"summary":     "Model Context Protocol (Streamable HTTP, 24h Bearer token auth)",
			"security":    []oaMap{{"bearerAuth": []string{}}, {"sessionCookie": []string{}}},
			"requestBody": oaMap{"required": true, "content": oaJSON(oaMap{"type": "object"})},
			"responses": oaMap{
				"200": oaMap{"description": "JSON-RPC 2.0 response or SSE stream.", "content": oaJSON(oaMap{"type": "object"})},
				"401": oaProblem("Valid Bearer token required."),
				"500": oaProblem("Internal server error."),
			},
		},
		"get": oaMap{
			"tags":     []string{"MCP"},
			"summary":  "Model Context Protocol SSE stream",
			"security": []oaMap{{"bearerAuth": []string{}}, {"sessionCookie": []string{}}},
			"responses": oaMap{
				"200": oaMap{"description": "MCP SSE stream.", "content": oaMap{"text/event-stream": oaMap{"schema": oaMap{"type": "string"}}}},
				"401": oaProblem("Valid Bearer token required."),
				"405": oaProblem("Method not allowed in stateless mode."),
				"500": oaProblem("Internal server error."),
			},
		},
		"delete": oaMap{
			"tags":     []string{"MCP"},
			"summary":  "Terminate Model Context Protocol session",
			"security": []oaMap{{"bearerAuth": []string{"openid"}}, {"sessionCookie": []string{}}},
			"responses": oaMap{
				"200": oaMap{"description": "MCP session terminated.", "content": oaJSON(oaMap{"type": "object"})},
				"401": oaProblem("Authentication required."),
				"405": oaProblem("Method not allowed in stateless mode."),
				"500": oaProblem("Internal server error."),
			},
		},
	}
	p["/api/v1/projects/{project}/assets"] = oaMap{
		"post": oaMap{
			"tags":        []string{"Projects"},
			"summary":     "Upload a project asset",
			"description": "For a file of up to about 15 MiB sent in one request; a larger one, and every video or 3D model, goes through the resumable upload (`/assets/uploads`). Images, fonts, PDF, text, CSS and JSON files are limited to 15 MiB. A video (MP4, WebM) or a 3D model (GLB, glTF) is limited to 50 MiB. The content is checked against the type it claims.",
			"security":    sec,
			"parameters":  []oaMap{projParam},
			"requestBody": oaMap{
				"required": true,
				"content":  oaMap{"multipart/form-data": oaMap{"schema": oaMap{"type": "object", "required": []string{"file"}, "properties": oaMap{"file": oaMap{"type": "string", "format": "binary"}}}}},
			},
			"responses": oaMap{"201": oaMap{"description": "Uploaded asset.", "content": oaJSON(oaRef("AssetUploadResult"))}, "400": oaProblem("Invalid file."), "413": oaProblem("The file is over the limit for its type."), "415": oaProblem("Unsupported asset file type.")},
		},
	}
	uploadParam := oaPathParam("id", "Upload ID, from the answer that started it.")
	offsetHeader := oaMap{"description": "How many bytes of the file the server has.", "schema": oaMap{"type": "integer", "format": "int64"}}
	p["/api/v1/projects/{project}/assets/uploads"] = oaMap{
		"post": oaMap{
			"tags":        []string{"Projects"},
			"summary":     "Start a resumable asset upload",
			"description": "A file that does not fit one short request (a video is up to 50 MiB) is sent in pieces: this starts the upload and names the size of a piece. The limits are those of a single upload (15 MiB, and 50 MiB for a video or a 3D model); at most four uploads of a project are open at once, and an unfinished one is forgotten after a day.",
			"security":    sec,
			"parameters":  []oaMap{projParam},
			"requestBody": oaMap{
				"required": true,
				"content": oaJSON(oaMap{"type": "object", "required": []string{"fileName", "size"}, "properties": oaMap{
					"fileName": oaMap{"type": "string"},
					"mimeType": oaMap{"type": "string"},
					"size":     oaMap{"type": "integer", "format": "int64", "description": "The size of the whole file in bytes."},
				}}),
			},
			"responses": oaMap{
				"201": oaMap{"description": "Upload started.", "content": oaJSON(oaMap{"type": "object", "properties": oaMap{
					"id":        oaMap{"type": "string"},
					"offset":    oaMap{"type": "integer"},
					"size":      oaMap{"type": "integer"},
					"chunkSize": oaMap{"type": "integer", "description": "The most bytes a piece may have."},
					"expiresAt": oaMap{"type": "string", "format": "date-time"},
				}})},
				"400": oaProblem("Invalid request."), "413": oaProblem("The file is over the limit for its type."),
				"415": oaProblem("Unsupported asset file type."), "429": oaProblemRetry("Too many uploads are open."),
			},
		},
	}
	p["/api/v1/projects/{project}/assets/uploads/{id}"] = oaMap{
		"head": oaMap{
			"tags":        []string{"Projects"},
			"summary":     "Where a resumable upload stands",
			"description": "Answers with `Upload-Offset`, the bytes the server has, which is where a client continues after an interruption.",
			"security":    sec,
			"parameters":  []oaMap{projParam, uploadParam},
			"responses":   oaMap{"204": oaMap{"description": "Known upload.", "headers": oaMap{"Upload-Offset": offsetHeader, "Upload-Length": offsetHeader}}, "404": oaProblem("Upload not found or expired.")},
		},
		"patch": oaMap{
			"tags":        []string{"Projects"},
			"summary":     "Send one piece of a resumable upload",
			"description": "`Content-Type: application/offset+octet-stream` and `Upload-Offset` (where this piece starts, which must be where the server left off). A piece at another offset is refused with 409 and the offset the server has, so a retry never writes a piece twice. The first piece decides what the file is, as a single upload does. The piece that completes the file stores it and answers 201 with the same body as a single upload.",
			"security":    sec,
			"parameters":  []oaMap{projParam, uploadParam},
			"requestBody": oaMap{"required": true, "content": oaMap{"application/offset+octet-stream": oaMap{"schema": oaMap{"type": "string", "format": "binary"}}}},
			"responses": oaMap{
				"201": oaMap{"description": "The file is complete and stored.", "content": oaJSON(oaRef("AssetUploadResult"))},
				"204": oaMap{"description": "Piece taken.", "headers": oaMap{"Upload-Offset": offsetHeader}},
				"400": oaProblem("Invalid piece."), "404": oaProblem("Upload not found or expired."),
				"409": oaProblem("The piece does not start where the server left off."),
				"413": oaProblem("The piece, or the file, is too large."), "415": oaProblem("Unsupported asset file type."),
			},
		},
		"delete": oaMap{
			"tags":       []string{"Projects"},
			"summary":    "Cancel a resumable upload",
			"security":   sec,
			"parameters": []oaMap{projParam, uploadParam},
			"responses":  oaMap{"204": oaMap{"description": "Forgotten."}},
		},
	}
	fileParam := oaPathParam("file", "Asset filename.")
	p["/api/v1/projects/{project}/assets/{file}"] = oaMap{
		"get": oaMap{
			"tags":        []string{"Projects"},
			"summary":     "Download a project asset",
			"description": "Answers byte ranges, so a browser can seek in a video.",
			"security":    sec,
			"parameters":  []oaMap{projParam, fileParam},
			"responses":   oaMap{"200": oaMap{"description": "Asset bytes.", "content": oaMap{"application/octet-stream": oaMap{"schema": oaMap{"type": "string", "format": "binary"}}}}, "404": oaProblem("Asset not found.")},
		},
		"delete": oaMap{
			"tags":       []string{"Projects"},
			"summary":    "Delete a project asset",
			"security":   sec,
			"parameters": []oaMap{projParam, fileParam},
			"responses":  oaMap{"204": oaMap{"description": "Deleted."}, "404": oaProblem("Asset not found.")},
		},
	}

	p["/api/v1/projects/{project}/migrations"] = oaMap{
		"get": oaMap{
			"tags":       []string{"Database"},
			"summary":    "List project migrations",
			"security":   sec,
			"parameters": []oaMap{projParam},
			"responses":  oaMap{"200": oaMap{"description": "Migration journal.", "content": oaJSON(oaArrayRef("MigrationRecord"))}},
		},
	}
	p["/api/v1/projects/{project}/migrations/{migration}/rollback"] = oaMap{
		"post": oaMap{
			"tags":       []string{"Database"},
			"summary":    "Rollback a migration",
			"security":   sec,
			"parameters": []oaMap{projParam, oaPathParam("migration", "Migration ID.")},
			"responses":  oaMap{"200": oaMap{"description": "Rollback result.", "content": oaJSON(oaRef("MigrationRecord"))}, "404": oaProblem("Migration not found.")},
		},
	}
	p["/api/v1/projects/{project}/connection"] = oaMap{
		"put": oaMap{
			"tags":        []string{"Database"},
			"summary":     "Save project database connection",
			"security":    sec,
			"parameters":  []oaMap{projParam},
			"requestBody": oaMap{"required": true, "content": oaJSON(oaRef("DBTestRequest"))},
			"responses":   oaMap{"200": oaMap{"description": "Saved connection.", "content": oaJSON(oaRef("ConnectionConfig"))}},
		},
		"get": oaMap{
			"tags":       []string{"Database"},
			"summary":    "Get project database connection",
			"security":   sec,
			"parameters": []oaMap{projParam},
			"responses":  oaMap{"200": oaMap{"description": "Connection summary.", "content": oaJSON(oaRef("ConnectionConfig"))}},
		},
		"delete": oaMap{
			"tags":       []string{"Database"},
			"summary":    "Delete project database connection",
			"security":   sec,
			"parameters": []oaMap{projParam},
			"responses":  oaMap{"204": oaMap{"description": "Deleted."}},
		},
	}
	p["/api/v1/projects/{project}/data"] = oaMap{
		"post": oaMap{
			"tags":        []string{"Database"},
			"summary":     "Run data explorer operation",
			"security":    sec,
			"parameters":  []oaMap{projParam},
			"requestBody": oaMap{"required": true, "content": oaJSON(oaRef("DataOperationRequest"))},
			"responses":   oaMap{"200": oaMap{"description": "Operation result.", "content": oaJSON(oaMap{"type": "object", "additionalProperties": true})}},
		},
	}
	p["/api/v1/projects/{project}/query"] = oaMap{
		"post": oaMap{
			"tags":        []string{"Database"},
			"summary":     "Execute SQL query",
			"security":    sec,
			"parameters":  []oaMap{projParam},
			"requestBody": oaMap{"required": true, "content": oaJSON(oaRef("QueryRequest"))},
			"responses":   oaMap{"200": oaMap{"description": "Query result.", "content": oaJSON(oaRef("QueryResult"))}},
		},
	}
	p["/api/v1/projects/{project}/query/history"] = oaMap{
		"get": oaMap{
			"tags":       []string{"Database"},
			"summary":    "List SQL query history",
			"security":   sec,
			"parameters": []oaMap{projParam},
			"responses":  oaMap{"200": oaMap{"description": "Recent queries.", "content": oaJSON(oaArrayRef("QueryHistoryItem"))}},
		},
		"delete": oaMap{
			"tags":       []string{"Database"},
			"summary":    "Clear SQL query history",
			"security":   sec,
			"parameters": []oaMap{projParam},
			"responses":  oaMap{"204": oaMap{"description": "Cleared."}},
		},
	}

	return p
}
