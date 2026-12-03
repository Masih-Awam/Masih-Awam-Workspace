package nodejs

import (
	"encoding/json"
	"fmt"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

var pathParamBraceRe = regexp.MustCompile(`\{([A-Za-z0-9_]+)\}`)

func emitNodeOpenAPI(proj ir.IRProject) []toolchain.File {
	spec := buildOpenAPISpec(proj)
	specBytes, err := json.MarshalIndent(spec, "", "  ")
	if err != nil {
		specBytes = []byte(`{"openapi":"3.1.0"}`)
	}
	specJSON := string(specBytes)

	ts := ir.GeneratedHeader + `export const DOCS_CSP =
  "default-src 'self' https://cdn.jsdelivr.net; script-src 'self' 'unsafe-inline' https://cdn.jsdelivr.net; style-src 'self' 'unsafe-inline' https://cdn.jsdelivr.net; img-src 'self' data: https:; font-src 'self' data: https://cdn.jsdelivr.net; connect-src 'self' http: https:; frame-ancestors 'none'";

export const OPENAPI_SPEC: Record<string, unknown> = ` + specJSON + `;

export function renderScalarDocsHtml(title: string, specUrl = "/openapi.json"): string {
  const safeTitle = title.replaceAll("<", "&lt;").replaceAll(">", "&gt;");
  return ` + "`<!doctype html>\n<html lang=\"en\">\n  <head>\n    <meta charset=\"utf-8\" />\n    <meta name=\"viewport\" content=\"width=device-width, initial-scale=1\" />\n    <title>${safeTitle} — API Docs</title>\n  </head>\n  <body>\n    <script id=\"api-reference\" data-url=\"${specUrl}\"></script>\n    <script src=\"https://cdn.jsdelivr.net/npm/@scalar/api-reference\"></script>\n  </body>\n</html>\n`" + `;
}
`
	return []toolchain.File{
		{Path: "openapi.json", Content: specJSON + "\n"},
		{Path: "src/infra/openapi.ts", Content: ts},
	}
}

func buildOpenAPISpec(proj ir.IRProject) map[string]any {
	schemas := map[string]any{
		"ProblemDetails": map[string]any{
			"type":     "object",
			"required": []string{"type", "title", "status", "detail", "instance", "code", "timestamp"},
			"properties": map[string]any{
				"type":      map[string]any{"type": "string", "format": "uri"},
				"title":     map[string]any{"type": "string"},
				"status":    map[string]any{"type": "integer", "format": "int32"},
				"detail":    map[string]any{"type": "string"},
				"instance":  map[string]any{"type": "string"},
				"code":      map[string]any{"type": "string"},
				"error":     map[string]any{"type": "string"},
				"traceId":   map[string]any{"type": "string"},
				"requestId": map[string]any{"type": "string"},
				"timestamp": map[string]any{"type": "string", "format": "date-time"},
			},
		},
	}

	for _, ent := range proj.Entities {
		props := map[string]any{}
		var req []string
		for _, a := range ent.Attributes {
			col := ir.ToCamel(a.Name)
			props[col] = jsonSchemaForTypeRef(proj, ir.IRTypeRef{DataType: a.DataType, RefEntityID: a.RefEntity})
			if a.Mandatory {
				req = append(req, col)
			}
		}
		schemaObj := map[string]any{"type": "object", "properties": props}
		if len(req) > 0 {
			schemaObj["required"] = req
		}
		schemas[ir.ToPascal(ent.Name)] = schemaObj
	}

	for _, st := range proj.Structures {
		props := map[string]any{}
		for _, a := range st.Attributes {
			props[ir.ToCamel(a.Name)] = jsonSchemaForParam(proj, a)
		}
		schemas[ir.ToPascal(st.Name)] = map[string]any{
			"type":       "object",
			"properties": props,
		}
	}

	problemMedia := map[string]any{
		"application/problem+json": map[string]any{
			"schema": map[string]any{"$ref": "#/components/schemas/ProblemDetails"},
		},
	}
	validationProblemMedia := map[string]any{
		"application/problem+json": map[string]any{
			"schema": map[string]any{"$ref": "#/components/schemas/ValidationProblemDetails"},
		},
	}
	allComponentResponses := map[string]map[string]any{
		"BadRequest":          {"description": "Bad Request (RFC 9457)", "content": problemMedia},
		"Unauthorized":        {"description": "Unauthorized (RFC 9457)", "content": problemMedia},
		"Forbidden":           {"description": "Forbidden (RFC 9457)", "content": problemMedia},
		"NotFound":            {"description": "Not Found (RFC 9457)", "content": problemMedia},
		"Conflict":            {"description": "Conflict (RFC 9457)", "content": problemMedia},
		"UnprocessableEntity": {"description": "Unprocessable Entity (RFC 9457)", "content": validationProblemMedia},
		"TooManyRequests": {
			"description": "Too Many Requests (RFC 9457)",
			"headers":     map[string]any{"Retry-After": map[string]any{"schema": map[string]any{"type": "integer"}}},
			"content":     problemMedia,
		},
		"InternalServerError": {"description": "Internal Server Error (RFC 9457)", "content": problemMedia},
		"BadGateway":          {"description": "Bad Gateway (RFC 9457)", "content": problemMedia},
		"ServiceUnavailable": {
			"description": "Service Unavailable (RFC 9457)",
			"headers":     map[string]any{"Retry-After": map[string]any{"schema": map[string]any{"type": "integer"}}},
			"content":     problemMedia,
		},
		"GatewayTimeout": {"description": "Gateway Timeout (RFC 9457)", "content": problemMedia},
	}
	usedComponentResponses := map[string]bool{}
	usesBearerAuth := false
	usesValidationProblem := false

	addErrorResp := func(opResponses map[string]any, code int, reasons []string) {
		key := strconv.Itoa(code)
		media := problemMedia
		if code == 422 {
			usesValidationProblem = true
			media = validationProblemMedia
		}
		if len(reasons) > 0 {
			respObj := map[string]any{
				"description": fmt.Sprintf("%s — %s", statusTitle(code), strings.Join(reasons, "; ")),
				"content":     media,
			}
			if code == 429 || code == 503 {
				respObj["headers"] = map[string]any{
					"Retry-After": map[string]any{"schema": map[string]any{"type": "integer"}},
				}
			}
			opResponses[key] = respObj
			return
		}
		if compName := componentResponseName(code); compName != "" {
			usedComponentResponses[compName] = true
			opResponses[key] = map[string]any{"$ref": "#/components/responses/" + compName}
			return
		}
		opResponses[key] = map[string]any{
			"description": fmt.Sprintf("%s (RFC 9457)", statusTitle(code)),
			"content":     media,
		}
	}

	paths := map[string]any{
		"/healthz": map[string]any{
			"get": map[string]any{
				"summary": "Health check",
				"tags":    []string{"Infra"},
				"responses": map[string]any{
					"200": map[string]any{
						"description": "Service is healthy",
						"content": map[string]any{
							"application/json": map[string]any{
								"schema": map[string]any{
									"type": "object",
									"properties": map[string]any{
										"ok":      map[string]any{"type": "boolean"},
										"service": map[string]any{"type": "string"},
									},
								},
							},
						},
					},
				},
			},
		},
	}

	for _, h := range proj.Handlers {
		tag := h.Name
		if tag == "" {
			tag = "API"
		}
		for _, op := range h.Ops {
			fullPath := normalizeHandlerPath(h.BasePath, op.Path)
			method := strings.ToLower(strings.TrimSpace(op.Method))
			switch method {
			case "get", "post", "put", "patch", "delete":
			default:
				method = "get"
			}

			contract := analyzeOperationContract(proj, h, op)
			okSchema := map[string]any{"type": "object"}
			var reqBodySchema map[string]any
			if sa, ok := proj.FindServerAction(op.ActionID); ok {
				if len(sa.Outputs) > 0 {
					outProps := map[string]any{}
					for _, out := range sa.Outputs {
						outProps[ir.ToCamel(out.Name)] = jsonSchemaForParam(proj, out)
					}
					okSchema = map[string]any{"type": "object", "properties": outProps}
				}
				if len(sa.Inputs) > 0 && (method == "post" || method == "put" || method == "patch") {
					inProps := map[string]any{}
					for _, in := range sa.Inputs {
						inProps[ir.ToCamel(in.Name)] = jsonSchemaForParam(proj, in)
					}
					reqBodySchema = map[string]any{"type": "object", "properties": inProps}
				}
			}

			opResponses := map[string]any{}
			if contract.successStatus == 204 {
				opResponses["204"] = map[string]any{"description": "No Content"}
			} else {
				opResponses[strconv.Itoa(contract.successStatus)] = map[string]any{
					"description": statusTitle(contract.successStatus),
					"content": map[string]any{
						"application/json": map[string]any{"schema": okSchema},
					},
				}
			}

			explicitCodes := make([]int, 0, len(contract.explicitErrors))
			for code := range contract.explicitErrors {
				explicitCodes = append(explicitCodes, code)
			}
			sort.Ints(explicitCodes)
			for _, code := range explicitCodes {
				addErrorResp(opResponses, code, contract.explicitErrors[code])
			}
			if reqBodySchema != nil {
				if _, exists := contract.explicitErrors[400]; !exists {
					addErrorResp(opResponses, 400, nil)
				}
			}
			if contract.hasAuth {
				if _, exists := contract.explicitErrors[401]; !exists {
					addErrorResp(opResponses, 401, nil)
				}
			}
			if len(contract.roles) > 0 {
				if _, exists := contract.explicitErrors[403]; !exists {
					addErrorResp(opResponses, 403, nil)
				}
			}
			if contract.hasAction {
				if _, exists := contract.explicitErrors[500]; !exists {
					addErrorResp(opResponses, 500, nil)
				}
			}
			if contract.hasExternalCall {
				for _, extCode := range []int{502, 503, 504} {
					if _, exists := contract.explicitErrors[extCode]; !exists {
						addErrorResp(opResponses, extCode, nil)
					}
				}
			}

			opObj := map[string]any{
				"operationId": ir.ToCamel(op.Name),
				"summary":     op.Name,
				"tags":        []string{tag},
				"responses":   opResponses,
			}
			var descParts []string
			if len(contract.roles) > 0 {
				descParts = append(descParts, "Required role(s): "+strings.Join(contract.roles, ", ")+".")
			}
			if h.AuthActionID != "" && op.AllowAnonymous {
				descParts = append(descParts, "Public endpoint (no authentication required).")
			}
			if len(descParts) > 0 {
				opObj["description"] = strings.Join(descParts, " ")
			}
			if matches := pathParamBraceRe.FindAllStringSubmatch(fullPath, -1); len(matches) > 0 {
				var params []map[string]any
				for _, m := range matches {
					params = append(params, map[string]any{
						"name":     m[1],
						"in":       "path",
						"required": true,
						"schema":   map[string]any{"type": "string"},
					})
				}
				opObj["parameters"] = params
			}
			if reqBodySchema != nil {
				opObj["requestBody"] = map[string]any{
					"required": true,
					"content": map[string]any{
						"application/json": map[string]any{"schema": reqBodySchema},
					},
				}
			}
			if contract.hasAuth {
				opObj["security"] = []map[string]any{{"bearerAuth": []string{}}}
				usesBearerAuth = true
			}

			pathItem, exists := paths[fullPath].(map[string]any)
			if !exists {
				pathItem = map[string]any{}
			}
			pathItem[method] = opObj
			paths[fullPath] = pathItem
		}
	}

	if len(proj.Workflows) > 0 {
		startResps := map[string]any{
			"201": map[string]any{"description": "Workflow started"},
		}
		addErrorResp(startResps, 400, nil)
		addErrorResp(startResps, 500, nil)
		paths["/api/workflows/{name}/start"] = map[string]any{
			"post": map[string]any{
				"operationId": "startWorkflowRun",
				"summary":     "Start workflow run",
				"tags":        []string{"Workflows"},
				"parameters": []map[string]any{
					{"name": "name", "in": "path", "required": true, "schema": map[string]any{"type": "string"}},
				},
				"responses": startResps,
			},
		}

		listTaskResps := map[string]any{
			"200": map[string]any{"description": "Task list"},
		}
		addErrorResp(listTaskResps, 500, nil)
		paths["/api/workflows/tasks"] = map[string]any{
			"get": map[string]any{
				"operationId": "listWorkflowTasks",
				"summary":     "List pending workflow tasks",
				"tags":        []string{"Workflows"},
				"responses":   listTaskResps,
			},
		}

		decideResps := map[string]any{
			"200": map[string]any{"description": "Decision recorded"},
		}
		addErrorResp(decideResps, 400, nil)
		addErrorResp(decideResps, 404, nil)
		addErrorResp(decideResps, 500, nil)
		paths["/api/workflows/tasks/{taskId}/decide"] = map[string]any{
			"post": map[string]any{
				"operationId": "decideWorkflowTask",
				"summary":     "Approve or reject a workflow task",
				"tags":        []string{"Workflows"},
				"parameters": []map[string]any{
					{"name": "taskId", "in": "path", "required": true, "schema": map[string]any{"type": "string"}},
				},
				"responses": decideResps,
			},
		}

		eventResps := map[string]any{
			"200": map[string]any{"description": "Event accepted"},
		}
		addErrorResp(eventResps, 400, nil)
		addErrorResp(eventResps, 500, nil)
		paths["/api/workflows/events/{eventName}"] = map[string]any{
			"post": map[string]any{
				"operationId": "triggerWorkflowEvent",
				"summary":     "Trigger a workflow event",
				"tags":        []string{"Workflows"},
				"parameters": []map[string]any{
					{"name": "eventName", "in": "path", "required": true, "schema": map[string]any{"type": "string"}},
				},
				"responses": eventResps,
			},
		}
	}

	if usesValidationProblem {
		schemas["ValidationError"] = map[string]any{
			"type":     "object",
			"required": []string{"pointer", "detail"},
			"properties": map[string]any{
				"pointer": map[string]any{"type": "string", "description": "RFC 6901 JSON Pointer to the invalid field (e.g. /request/email)"},
				"detail":  map[string]any{"type": "string", "description": "Human-readable explanation of why the field failed validation"},
				"code":    map[string]any{"type": "string", "description": "Machine-readable validation rule code (e.g. required, invalid_format)"},
			},
		}
		schemas["ValidationProblemDetails"] = map[string]any{
			"allOf": []map[string]any{
				{"$ref": "#/components/schemas/ProblemDetails"},
				{
					"type":     "object",
					"required": []string{"errors"},
					"properties": map[string]any{
						"errors": map[string]any{
							"type":        "array",
							"description": "Field-level validation failures (RFC 9457 §3.2 extension member)",
							"items":       map[string]any{"$ref": "#/components/schemas/ValidationError"},
						},
					},
				},
			},
		}
	}

	responses := map[string]any{}
	for name, val := range allComponentResponses {
		if usedComponentResponses[name] {
			responses[name] = val
		}
	}
	components := map[string]any{
		"schemas":   schemas,
		"responses": responses,
	}
	if usesBearerAuth {
		components["securitySchemes"] = map[string]any{
			"bearerAuth": map[string]any{
				"type":         "http",
				"scheme":       "bearer",
				"bearerFormat": "JWT",
			},
		}
	}

	desc := strings.TrimSpace(proj.Description)
	if desc == "" {
		desc = fmt.Sprintf("Generated by Masih Awam Studio (%s / %s). Errors follow RFC 9457 with W3C Trace Context.", proj.StackID, proj.FrameworkID)
	}
	return map[string]any{
		"openapi": "3.1.0",
		"info": map[string]any{
			"title":       proj.Name,
			"version":     "0.1.0",
			"description": desc,
		},
		"servers": []map[string]any{
			{"url": "/", "description": "Current server"},
		},
		"paths":      paths,
		"components": components,
	}
}

type opContract struct {
	successStatus   int
	explicitErrors  map[int][]string
	roles           []string
	hasExternalCall bool
	hasAuth         bool
	hasAction       bool
}

func analyzeOperationContract(proj ir.IRProject, h ir.IRHandler, op ir.IRHandlerOp) opContract {
	c := opContract{
		successStatus:  200,
		explicitErrors: map[int][]string{},
	}
	roleSet := map[string]bool{}
	if op.AuthRole != "" {
		roleSet[op.AuthRole] = true
	}
	visited := map[string]bool{}

	var walkFlow func(flow ir.IRFlow, isRepo bool, isPrimary bool)
	walkFlow = func(flow ir.IRFlow, isRepo bool, isPrimary bool) {
		key := fmt.Sprintf("%v:%s", isRepo, flow.ID)
		if visited[key] {
			return
		}
		visited[key] = true

		for _, n := range flow.Nodes {
			switch n.Type {
			case "raiseException":
				defStatus := 400
				if isRepo {
					defStatus = 500
				}
				status := parseStatusCode(n.Props["status"], defStatus)
				reason := cleanExceptionReason(n)
				existing := c.explicitErrors[status]
				if reason != "" {
					seen := false
					for _, r := range existing {
						if r == reason {
							seen = true
							break
						}
					}
					if !seen {
						existing = append(existing, reason)
					}
				}
				c.explicitErrors[status] = existing
			case "httpResponse":
				if isPrimary {
					st := parseStatusCode(n.Props["status"], 200)
					if st >= 200 && st < 300 {
						c.successStatus = st
					}
				}
			case "checkRole":
				roleName := strings.TrimSpace(proj.RoleNameByID(n.Props["roleId"]))
				if roleName != "" {
					roleSet[roleName] = true
				}
			case "callExternalService", "callServiceOperation":
				c.hasExternalCall = true
			case "runServerAction":
				if callee, ok := proj.FindServerAction(n.Props["actionId"]); ok {
					walkFlow(callee, false, false)
				}
			case "runRepositoryAction":
				if callee, ok := proj.FindRepositoryAction(n.Props["actionId"]); ok {
					walkFlow(callee, true, false)
				}
			}
		}
	}

	if h.AuthActionID != "" && !op.AllowAnonymous {
		c.hasAuth = true
		if authSA, ok := proj.FindServerAction(h.AuthActionID); ok {
			walkFlow(authSA, false, false)
		}
	}
	if sa, ok := proj.FindServerAction(op.ActionID); ok {
		c.hasAction = true
		walkFlow(sa, false, true)
	}

	for r := range roleSet {
		c.roles = append(c.roles, r)
	}
	sort.Strings(c.roles)
	return c
}

func cleanExceptionReason(n ir.IRNode) string {
	raw := strings.TrimSpace(n.Props["message"])
	if len(raw) >= 2 && !strings.Contains(raw, "+") {
		if (raw[0] == '"' && raw[len(raw)-1] == '"') || (raw[0] == '\'' && raw[len(raw)-1] == '\'') {
			raw = strings.TrimSpace(raw[1 : len(raw)-1])
		}
	}
	if raw != "" && raw != "RaiseError" {
		return raw
	}
	name := strings.TrimSpace(n.Name)
	if name != "" && name != "RaiseError" {
		return name
	}
	return ""
}

func componentResponseName(code int) string {
	switch code {
	case 400:
		return "BadRequest"
	case 401:
		return "Unauthorized"
	case 403:
		return "Forbidden"
	case 404:
		return "NotFound"
	case 409:
		return "Conflict"
	case 422:
		return "UnprocessableEntity"
	case 429:
		return "TooManyRequests"
	case 500:
		return "InternalServerError"
	case 502:
		return "BadGateway"
	case 503:
		return "ServiceUnavailable"
	case 504:
		return "GatewayTimeout"
	default:
		return ""
	}
}

func statusTitle(code int) string {
	switch code {
	case 200:
		return "Success"
	case 201:
		return "Created"
	case 202:
		return "Accepted"
	case 204:
		return "No Content"
	case 400:
		return "Bad Request"
	case 401:
		return "Unauthorized"
	case 403:
		return "Forbidden"
	case 404:
		return "Not Found"
	case 409:
		return "Conflict"
	case 422:
		return "Unprocessable Entity"
	case 429:
		return "Too Many Requests"
	case 500:
		return "Internal Server Error"
	case 502:
		return "Bad Gateway"
	case 503:
		return "Service Unavailable"
	case 504:
		return "Gateway Timeout"
	default:
		return fmt.Sprintf("HTTP %d", code)
	}
}

func jsonSchemaForParam(proj ir.IRProject, p ir.IRParam) map[string]any {
	if strings.EqualFold(strings.TrimSpace(p.DataType), "list") {
		if p.Item != nil {
			return map[string]any{"type": "array", "items": jsonSchemaForTypeRef(proj, *p.Item)}
		}
		return map[string]any{"type": "array", "items": map[string]any{}}
	}
	return jsonSchemaForTypeRef(proj, ir.IRTypeRef{
		DataType:       p.DataType,
		RefEntityID:    p.RefEntityID,
		RefStructureID: p.RefStructureID,
	})
}

func jsonSchemaForTypeRef(proj ir.IRProject, ref ir.IRTypeRef) map[string]any {
	switch strings.ToLower(strings.TrimSpace(ref.DataType)) {
	case "structure":
		if st, ok := proj.FindStructure(ref.RefStructureID); ok {
			return map[string]any{"$ref": "#/components/schemas/" + ir.ToPascal(st.Name)}
		}
		return map[string]any{"type": "object"}
	case "record":
		if ent, ok := proj.FindEntity(ref.RefEntityID); ok {
			return map[string]any{"$ref": "#/components/schemas/" + ir.ToPascal(ent.Name)}
		}
		return map[string]any{"type": "object"}
	case "integer", "longinteger":
		return map[string]any{"type": "integer"}
	case "decimal", "currency":
		return map[string]any{"type": "number"}
	case "boolean":
		return map[string]any{"type": "boolean"}
	case "datetime":
		return map[string]any{"type": "string", "format": "date-time"}
	case "date":
		return map[string]any{"type": "string", "format": "date"}
	case "email":
		return map[string]any{"type": "string", "format": "email"}
	default:
		return map[string]any{"type": "string"}
	}
}
