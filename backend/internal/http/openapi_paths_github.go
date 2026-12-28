package httpapi

func openapiPathsGitHub() map[string]any {
	p := oaMap{}
	sec := oaSession()
	projectParam := oaPathParam("project", "Project identifier.")
	grantParam := oaPathParam("grantId", "GitHub grant identifier.")
	okJSON := oaMap{"200": oaMap{"description": "Success.", "content": oaJSON(oaMap{"type": "object"})}}
	createdJSON := oaMap{"201": oaMap{"description": "Created.", "content": oaJSON(oaMap{"type": "object"})}}
	objBody := oaMap{"required": false, "content": oaJSON(oaMap{"type": "object"})}

	p["/api/v1/github/status"] = oaMap{"get": oaMap{"tags": []string{"GitHub"}, "summary": "GitHub OAuth connection status", "security": sec, "responses": okJSON}}
	p["/api/v1/github/oauth/start"] = oaMap{"get": oaMap{"tags": []string{"GitHub"}, "summary": "Start GitHub App OAuth PKCE flow", "security": sec, "responses": oaMap{"303": oaMap{"description": "Redirect to GitHub authorization."}}}}
	p["/api/v1/github/callback"] = oaMap{"get": oaMap{"tags": []string{"GitHub"}, "summary": "Handle GitHub App OAuth callback", "security": sec, "responses": oaMap{"303": oaMap{"description": "Redirect back to Workspace."}}}}
	p["/api/v1/github/device/start"] = oaMap{"post": oaMap{"tags": []string{"GitHub"}, "summary": "Start GitHub App Device Flow", "security": sec, "requestBody": objBody, "responses": okJSON}}
	p["/api/v1/github/device/poll"] = oaMap{"post": oaMap{"tags": []string{"GitHub"}, "summary": "Poll GitHub App Device Flow status", "security": sec, "requestBody": objBody, "responses": okJSON}}
	p["/api/v1/github/desktop/start"] = oaMap{"post": oaMap{"tags": []string{"GitHub"}, "summary": "Start GitHub OAuth handoff bound to the authenticated desktop instance", "security": sec, "requestBody": objBody, "responses": okJSON}}
	p["/api/v1/github/desktop/authorize"] = oaMap{"get": oaMap{"tags": []string{"GitHub"}, "summary": "System-browser GitHub authorization entry for a desktop handoff", "parameters": []oaMap{oaQueryParam("handoff", "Desktop handoff id.", true, oaMap{"type": "string"})}, "responses": oaMap{"303": oaRedirect("Redirect to GitHub authorization."), "400": oaHTML("Expired or unknown handoff.")}}}
	p["/api/v1/github/desktop/status"] = oaMap{"post": oaMap{"tags": []string{"GitHub"}, "summary": "Poll desktop GitHub authorization completion", "security": sec, "requestBody": objBody, "responses": okJSON}}
	p["/api/v1/github/desktop/cancel"] = oaMap{"post": oaMap{"tags": []string{"GitHub"}, "summary": "Cancel a desktop GitHub authorization handoff", "security": sec, "requestBody": objBody, "responses": okJSON}}
	p["/api/v1/github/disconnect"] = oaMap{"post": oaMap{"tags": []string{"GitHub"}, "summary": "Disconnect GitHub account", "security": sec, "requestBody": objBody, "responses": okJSON}}
	p["/api/v1/github/installations"] = oaMap{"get": oaMap{"tags": []string{"GitHub"}, "summary": "List accessible GitHub App installations", "security": sec, "responses": okJSON}}
	p["/api/v1/github/repositories"] = oaMap{
		"get":  oaMap{"tags": []string{"GitHub"}, "summary": "List accessible GitHub repositories", "security": sec, "responses": okJSON},
		"post": oaMap{"tags": []string{"GitHub"}, "summary": "Create a GitHub repository", "security": sec, "requestBody": objBody, "responses": createdJSON},
	}
	p["/api/v1/github/repositories/branches"] = oaMap{"get": oaMap{"tags": []string{"GitHub"}, "summary": "List branches for an accessible GitHub repository", "security": sec, "responses": okJSON}}
	p["/api/v1/github/repositories/detect-mode"] = oaMap{"get": oaMap{"tags": []string{"GitHub"}, "summary": "Detect authoring mode (lowcode/highcode) for a GitHub repository", "security": sec, "responses": okJSON}}
	p["/api/v1/github/import"] = oaMap{"post": oaMap{"tags": []string{"GitHub"}, "summary": "Import a GitHub repository into Workspace", "security": sec, "requestBody": objBody, "responses": createdJSON}}

	p["/api/v1/projects/{project}/github"] = oaMap{"get": oaMap{"tags": []string{"GitHub"}, "summary": "Get project GitHub source control status and diffs", "security": sec, "parameters": []oaMap{projectParam}, "responses": okJSON}}
	p["/api/v1/projects/{project}/github/file-diff"] = oaMap{"get": oaMap{"tags": []string{"GitHub"}, "summary": "Get local vs remote content diff for a single project file", "security": sec, "parameters": []oaMap{projectParam}, "responses": okJSON}}
	p["/api/v1/projects/{project}/github/stage"] = oaMap{"post": oaMap{"tags": []string{"GitHub"}, "summary": "Stage file snapshots or deletions", "security": sec, "parameters": []oaMap{projectParam}, "requestBody": objBody, "responses": okJSON}}
	p["/api/v1/projects/{project}/github/unstage"] = oaMap{"post": oaMap{"tags": []string{"GitHub"}, "summary": "Unstage staged entries", "security": sec, "parameters": []oaMap{projectParam}, "requestBody": objBody, "responses": okJSON}}
	p["/api/v1/projects/{project}/github/commit"] = oaMap{"post": oaMap{"tags": []string{"GitHub"}, "summary": "Create durable local commit from staged entries", "security": sec, "parameters": []oaMap{projectParam}, "requestBody": objBody, "responses": createdJSON}}
	p["/api/v1/projects/{project}/github/push"] = oaMap{"post": oaMap{"tags": []string{"GitHub"}, "summary": "Push pending local commits to GitHub", "security": sec, "parameters": []oaMap{projectParam}, "requestBody": objBody, "responses": okJSON}}
	p["/api/v1/projects/{project}/github/history"] = oaMap{"get": oaMap{"tags": []string{"GitHub"}, "summary": "List GitHub commit history and pending local commits", "security": sec, "parameters": []oaMap{projectParam}, "responses": okJSON}}
	p["/api/v1/projects/{project}/github/commits/{sha}"] = oaMap{"get": oaMap{"tags": []string{"GitHub"}, "summary": "Get commit metadata and file inventory", "security": sec, "parameters": []oaMap{projectParam, oaPathParam("sha", "Commit SHA or local commit ID.")}, "responses": okJSON}}
	p["/api/v1/projects/{project}/github/commits/{sha}/file-diff"] = oaMap{"get": oaMap{"tags": []string{"GitHub"}, "summary": "Get single file patch/diff for a commit on demand", "security": sec, "parameters": []oaMap{projectParam, oaPathParam("sha", "Commit SHA or local commit ID.")}, "responses": okJSON}}
	p["/api/v1/projects/{project}/github/link"] = oaMap{"post": oaMap{"tags": []string{"GitHub"}, "summary": "Link project to a GitHub repository", "security": sec, "parameters": []oaMap{projectParam}, "requestBody": objBody, "responses": okJSON}}
	p["/api/v1/projects/{project}/github/unlink"] = oaMap{"post": oaMap{"tags": []string{"GitHub"}, "summary": "Unlink project from GitHub repository", "security": sec, "parameters": []oaMap{projectParam}, "requestBody": objBody, "responses": okJSON}}
	p["/api/v1/projects/{project}/github/branches"] = oaMap{
		"get":  oaMap{"tags": []string{"GitHub"}, "summary": "List branches on linked GitHub repository", "security": sec, "parameters": []oaMap{projectParam}, "responses": okJSON},
		"post": oaMap{"tags": []string{"GitHub"}, "summary": "Create a branch on linked GitHub repository", "security": sec, "parameters": []oaMap{projectParam}, "requestBody": objBody, "responses": createdJSON},
	}
	p["/api/v1/projects/{project}/github/branch"] = oaMap{"post": oaMap{"tags": []string{"GitHub"}, "summary": "Switch bound GitHub branch", "security": sec, "parameters": []oaMap{projectParam}, "requestBody": objBody, "responses": okJSON}}
	p["/api/v1/projects/{project}/github/commit-push"] = oaMap{"post": oaMap{"tags": []string{"GitHub"}, "summary": "Commit and push Workspace revision to GitHub", "security": sec, "parameters": []oaMap{projectParam}, "requestBody": objBody, "responses": okJSON}}
	p["/api/v1/projects/{project}/github/pull"] = oaMap{"post": oaMap{"tags": []string{"GitHub"}, "summary": "Pull pinned GitHub commit into Workspace", "security": sec, "parameters": []oaMap{projectParam}, "requestBody": objBody, "responses": okJSON}}
	p["/api/v1/projects/{project}/github/recovery/reconcile"] = oaMap{"post": oaMap{"tags": []string{"GitHub"}, "summary": "Owner-authorized GitHub sync journal recovery reconciliation", "security": sec, "parameters": []oaMap{projectParam}, "requestBody": objBody, "responses": okJSON}}
	p["/api/v1/projects/{project}/github/pull-requests"] = oaMap{"post": oaMap{"tags": []string{"GitHub"}, "summary": "Open a GitHub pull request", "security": sec, "parameters": []oaMap{projectParam}, "requestBody": objBody, "responses": createdJSON}}
	p["/api/v1/projects/{project}/github/grants"] = oaMap{
		"get":  oaMap{"tags": []string{"GitHub"}, "summary": "List scoped GitHub MCP grants", "security": sec, "parameters": []oaMap{projectParam}, "responses": okJSON},
		"post": oaMap{"tags": []string{"GitHub"}, "summary": "Issue a scoped GitHub MCP grant", "security": sec, "parameters": []oaMap{projectParam}, "requestBody": objBody, "responses": createdJSON},
	}
	p["/api/v1/projects/{project}/github/grants/{grantId}/revoke"] = oaMap{"post": oaMap{"tags": []string{"GitHub"}, "summary": "Revoke a scoped GitHub MCP grant", "security": sec, "parameters": []oaMap{projectParam, grantParam}, "requestBody": objBody, "responses": okJSON}}
	return p
}
