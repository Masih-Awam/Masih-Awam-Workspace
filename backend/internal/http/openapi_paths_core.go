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
					"description": "Service is up. Also sets `X-Source-Revision`.",
					"headers":     oaMap{"X-Source-Revision": oaMap{"description": "Build commit revision.", "schema": oaMap{"type": "string"}}},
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
	p["/.well-known/oauth-protected-resource"] = oaMap{
		"get": oaMap{
			"tags":      []string{"OIDC"},
			"summary":   "OAuth 2.1 Protected Resource Metadata (RFC 9728)",
			"responses": oaMap{"200": oaMap{"description": "Protected resource metadata for /mcp.", "content": oaJSON(oaMap{"type": "object"})}},
		},
	}
	p["/.well-known/oauth-protected-resource/mcp"] = oaMap{
		"get": oaMap{
			"tags":      []string{"OIDC"},
			"summary":   "OAuth 2.1 Protected Resource Metadata for /mcp",
			"responses": oaMap{"200": oaMap{"description": "Protected resource metadata for /mcp.", "content": oaJSON(oaMap{"type": "object"})}},
		},
	}
	p["/.well-known/oauth-authorization-server"] = oaMap{
		"get": oaMap{
			"tags":      []string{"OIDC"},
			"summary":   "OAuth 2.1 Authorization Server Metadata (RFC 8414)",
			"responses": oaMap{"200": oaMap{"description": "Authorization server metadata including loopback DCR.", "content": oaJSON(oaMap{"type": "object"})}},
		},
	}
	p["/oauth/register"] = oaMap{
		"post": oaMap{
			"tags":        []string{"OIDC"},
			"summary":     "Dynamic Client Registration (RFC 7591, loopback/native PKCE only)",
			"requestBody": oaMap{"required": true, "content": oaJSON(oaMap{"type": "object"})},
			"responses":   oaMap{"201": oaMap{"description": "Registered public PKCE client.", "content": oaJSON(oaMap{"type": "object"})}, "400": oaProblem("Invalid redirect_uri or client metadata.")},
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
			"description": "Starts an OIDC authorization code + PKCE flow; redirects to `/oidc/login` or back to the client.",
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
	p["/oidc/login"] = oaMap{
		"get": oaMap{
			"tags":       []string{"OIDC"},
			"summary":    "Hosted login page",
			"parameters": []oaMap{oaQueryParam("next", "Safe relative return path.", false, oaMap{"type": "string"})},
			"responses":  oaMap{"200": oaHTML("Sign-in HTML form.")},
		},
		"post": oaMap{
			"tags":    []string{"OIDC"},
			"summary": "Submit hosted login form",
			"requestBody": oaMap{
				"required": true,
				"content": oaMap{
					"application/x-www-form-urlencoded": oaMap{
						"schema": oaMap{
							"type":       "object",
							"required":   []string{"email", "password", "csrf"},
							"properties": oaMap{"email": oaMap{"type": "string"}, "password": oaMap{"type": "string"}, "csrf": oaMap{"type": "string"}, "next": oaMap{"type": "string"}},
						},
					},
				},
			},
			"responses": oaMap{"303": oaRedirect("Redirect on successful sign-in."), "401": oaHTML("Invalid credentials."), "403": oaHTML("Expired CSRF form."), "429": oaProblemRetry("Too many login attempts.")},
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
			"summary": "Check whether initial administrator setup is still pending",
			"responses": oaMap{
				"200": oaMap{
					"description": "Setup status.",
					"content": oaJSON(oaMap{
						"type":     "object",
						"required": []string{"setupRequired"},
						"properties": oaMap{
							"setupRequired": oaMap{"type": "boolean"},
						},
					}),
				},
			},
		},
	}

	p["/api/v1/auth/check-email"] = oaMap{
		"post": oaMap{
			"tags":        []string{"Session"},
			"summary":     "Check whether initial setup or password sign-in is needed for email step",
			"requestBody": oaMap{"required": true, "content": oaJSON(oaRef("CheckEmailRequest"))},
			"responses": oaMap{
				"200": oaMap{"description": "Email check result.", "content": oaJSON(oaRef("CheckEmailResponse"))},
				"422": oaProblem("Invalid email address."),
				"429": oaProblemRetry("Too many attempts."),
			},
		},
	}
	p["/api/v1/auth/setup"] = oaMap{
		"post": oaMap{
			"tags":        []string{"Session"},
			"summary":     "Create the initial administrator account and sign in",
			"requestBody": oaMap{"required": true, "content": oaJSON(oaRef("SetupAdminRequest"))},
			"responses": oaMap{
				"204": oaMap{"description": "Administrator created; HttpOnly session cookie set."},
				"409": oaProblem("Administrator account already exists."),
				"422": oaProblem("Invalid email, weak password, or password mismatch."),
				"429": oaProblemRetry("Too many setup attempts."),
			},
		},
	}
	p["/api/v1/auth/change-password"] = oaMap{
		"post": oaMap{
			"tags":        []string{"Session"},
			"summary":     "Change signed-in user password",
			"security":    sec,
			"requestBody": oaMap{"required": true, "content": oaJSON(oaRef("ChangePasswordRequest"))},
			"responses": oaMap{
				"204": oaMap{"description": "Password updated and existing sessions revoked."},
				"401": oaProblem("Not signed in or current password is incorrect."),
				"422": oaProblem("Validation failed."),
				"429": oaProblemRetry("Too many attempts."),
			},
		},
	}
	p["/api/v1/login"] = oaMap{
		"post": oaMap{
			"tags":        []string{"Session"},
			"summary":     "Sign in to Workspace",
			"requestBody": oaMap{"required": true, "content": oaJSON(oaRef("LoginRequest"))},
			"responses":   oaMap{"200": oaMap{"description": "Signed in; session cookie set.", "content": oaJSON(oaRef("Me"))}, "401": oaProblem("Invalid credentials."), "429": oaProblemRetry("Too many login attempts.")},
		},
	}
	p["/api/v1/logout"] = oaMap{
		"post": oaMap{
			"tags":      []string{"Session"},
			"summary":   "Sign out",
			"security":  sec,
			"responses": oaMap{"204": oaMap{"description": "Signed out."}},
		},
	}
	p["/api/v1/me"] = oaMap{
		"get": oaMap{
			"tags":      []string{"Session"},
			"summary":   "Current signed-in user",
			"security":  sec,
			"responses": oaMap{"200": oaMap{"description": "Account profile.", "content": oaJSON(oaRef("Me"))}, "401": oaProblem("Not signed in.")},
		},
	}
	p["/api/v1/skills"] = oaMap{
		"get": oaMap{
			"tags":      []string{"Session"},
			"summary":   "List built-in Agent Skills and their HTTP URLs",
			"responses": oaMap{"200": oaMap{"description": "Agent Skills manifest.", "content": oaJSON(oaMap{"type": "object"})}},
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
	p["/api/v1/projects/{project}/events"] = oaMap{
		"get": oaMap{
			"tags":       []string{"Projects"},
			"summary":    "Subscribe to live project events (SSE)",
			"security":   sec,
			"parameters": []oaMap{projParam},
			"responses": oaMap{
				"200": oaMap{"description": "Server-Sent Events stream of project.updated and project.deleted events.", "content": oaMap{"text/event-stream": oaMap{"schema": oaMap{"type": "string"}}}},
				"401": oaProblem("Not signed in."),
				"404": oaProblem("Project not found."),
				"500": oaProblem("Internal server error."),
			},
		},
	}
	p["/mcp"] = oaMap{
		"post": oaMap{
			"tags":        []string{"MCP"},
			"summary":     "Model Context Protocol (Streamable HTTP)",
			"security":    []oaMap{{"bearerAuth": []string{"openid"}}, {"sessionCookie": []string{}}},
			"requestBody": oaMap{"required": true, "content": oaJSON(oaMap{"type": "object"})},
			"responses": oaMap{
				"200": oaMap{"description": "JSON-RPC 2.0 response or SSE stream.", "content": oaJSON(oaMap{"type": "object"})},
				"401": oaProblem("Authentication required."),
				"500": oaProblem("Internal server error."),
			},
		},
		"get": oaMap{
			"tags":     []string{"MCP"},
			"summary":  "Model Context Protocol SSE stream",
			"security": []oaMap{{"bearerAuth": []string{"openid"}}, {"sessionCookie": []string{}}},
			"responses": oaMap{
				"200": oaMap{"description": "MCP SSE stream.", "content": oaMap{"text/event-stream": oaMap{"schema": oaMap{"type": "string"}}}},
				"401": oaProblem("Authentication required."),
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
	p["/api/v1/projects/{project}/dependencies"] = oaMap{
		"get": oaMap{
			"tags":       []string{"Projects"},
			"summary":    "Inspect project dependency graph and vulnerability audit",
			"security":   sec,
			"parameters": []oaMap{projParam},
			"responses":  oaMap{"200": oaMap{"description": "Dependency graph and audit report.", "content": oaJSON(oaMap{"type": "object"})}},
		},
	}
	p["/api/v1/projects/{project}/dependencies/overrides"] = oaMap{
		"put": oaMap{
			"tags":        []string{"Projects"},
			"summary":     "Update project dependency version overrides",
			"security":    sec,
			"parameters":  []oaMap{projParam},
			"requestBody": oaMap{"required": true, "content": oaJSON(oaMap{"type": "object"})},
			"responses":   oaMap{"200": oaMap{"description": "Updated dependency overrides.", "content": oaJSON(oaMap{"type": "object"})}},
		},
	}

	return p
}
