package httpapi

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
)

const redactedSecretPlaceholder = "[REDACTED]"

var (
	pemPrivateKeyPattern = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----[\s\S]*?-----END [A-Z0-9 ]*PRIVATE KEY-----`)
	dsnCredentialsRe     = regexp.MustCompile(`(?i)\b(postgres(?:ql)?|mysql|mariadb|mongodb(?:\+srv)?|redis(?:s)?|amqp(?:s)?|mssql)://[^/\s:@]+:[^/\s@]+@`)
	httpUserinfoRe       = regexp.MustCompile(`(?i)\b(https?://)[^/\s:@]+:[^/\s@]+@`)
	providerKeyPatterns  = []*regexp.Regexp{
		regexp.MustCompile(`\b(?:sk|pk)_(?:live|test)_[A-Za-z0-9]{16,}\b`),
		regexp.MustCompile(`\bsk-(?:proj-|ant-)?[A-Za-z0-9_-]{20,}\b`),
		regexp.MustCompile(`\b(?:ghp|gho|ghu|ghs|ghr)_[A-Za-z0-9]{20,}\b`),
		regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9_]{20,}\b`),
		regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`),
		regexp.MustCompile(`\bAIza[0-9A-Za-z\-_]{35}\b`),
		regexp.MustCompile(`\bxox[baprs]-[0-9A-Za-z-]{10,}\b`),
		regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\b`),
	}
	authHeaderPattern    = regexp.MustCompile(`(?i)\b(Bearer|Basic)\s+[A-Za-z0-9._~+/-]{16,}=*`)
	safeIdentifierRe     = regexp.MustCompile(`^[A-Za-z0-9_.:/-]{1,80}$`)
	safeColorValueRe     = regexp.MustCompile(`^(?:#[0-9A-Fa-f]{3,8}|(?:rgb|rgba|hsl|hsla|oklch|oklab)\([^;{}]{1,64}\)|var\(--[A-Za-z0-9_-]{1,48}\)|[a-zA-Z]{3,24})$`)
	safeFontValueRe      = regexp.MustCompile(`^[A-Za-z0-9 ,'"_-]{1,120}$`)
	safeRadiusValueRe    = regexp.MustCompile(`^(?:\d+(?:\.\d+)?(?:px|rem|em|%)|0|none|sm|md|lg|xl|2xl|3xl|full)$`)
	safePrimitiveDefault = regexp.MustCompile(`^(?:true|false|-?\d+(?:\.\d+)?)$`)
	safeBindingRefRe     = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z0-9_]+|\[[0-9]+\])*$`)
	sqlStringLiteralRe   = regexp.MustCompile(`'(?:[^']|'')*'`)
)

// Intentional sharing vs. structured redaction policy (OWASP LLM02 / Secrets Management):
// - Structural metadata (IDs, routes, element names, CSS classes, design tokens, safe variable
//   references like `state.user.name` / `inputs.id`, SQL bind placeholders `$1`) and scrubbed UI
//   display labels are intentionally shared so the assistant can reason about the project.
// - URLs, widget `in:*` bindings, SQL string literals, flow assignments, and secret env/var values
//   are sanitized through structured field policies rather than relying on regex scrubbing alone.

var allowedFlowPropKeys = map[string]bool{
	"operation": true, "algorithm": true, "method": true, "path": true, "route": true,
	"entityId": true, "queryId": true, "actionId": true, "workflowId": true, "screenId": true,
	"secretEnvId": true, "table": true, "kind": true, "typ": true, "issuer": true,
	"audience": true, "subject": true, "requiredClaims": true, "expiresIn": true,
	"branch": true, "label": true, "domId": true, "shellRole": true, "variant": true,
	"size": true, "icon": true, "name": true, "title": true,
}

// sanitizeStructuredURL strips userinfo, query parameters, and fragments from URLs/addresses
// so opaque credentials in ?api_key=... or user:pass@host are removed before AI calls.
// Ref: OWASP Secrets Management Cheat Sheet; OWASP LLM02.
func sanitizeStructuredURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return redactedSecretPlaceholder
	}
	u.User = nil
	u.RawQuery = ""
	u.Fragment = ""
	u.RawFragment = ""
	if u.Scheme == "" && u.Host == "" && !strings.HasPrefix(u.Path, "/") {
		if safeIdentifierRe.MatchString(u.Path) {
			return u.Path
		}
		return redactedSecretPlaceholder
	}
	return redactSensitiveText(u.String())
}

func sanitizeIdentifierValue(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if safeIdentifierRe.MatchString(trimmed) {
		return trimmed
	}
	return redactedSecretPlaceholder
}

func sanitizeHandlersMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		sk := sanitizeIdentifierValue(k)
		if sk == "" {
			continue
		}
		out[sk] = sanitizeIdentifierValue(v)
	}
	return out
}

func sanitizeColorMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		sk := sanitizeIdentifierValue(k)
		if sk == "" {
			continue
		}
		trimmed := strings.TrimSpace(v)
		if safeColorValueRe.MatchString(trimmed) {
			out[sk] = trimmed
		} else {
			out[sk] = redactedSecretPlaceholder
		}
	}
	return out
}

func sanitizeFontMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		sk := sanitizeIdentifierValue(k)
		if sk == "" {
			continue
		}
		trimmed := strings.TrimSpace(v)
		if safeFontValueRe.MatchString(trimmed) && !strings.Contains(strings.ToLower(trimmed), "url(") {
			out[sk] = trimmed
		} else {
			out[sk] = redactedSecretPlaceholder
		}
	}
	return out
}

func sanitizeRadius(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if safeRadiusValueRe.MatchString(trimmed) {
		return trimmed
	}
	return redactedSecretPlaceholder
}

func sanitizeExpressionOrLiteral(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if safePrimitiveDefault.MatchString(trimmed) {
		return trimmed
	}
	if safeBindingRefRe.MatchString(trimmed) && !ir.IsSecretEnvName(trimmed) {
		return trimmed
	}
	return redactedSecretPlaceholder
}

func sanitizeSQLLiterals(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	scrubbed := sqlStringLiteralRe.ReplaceAllString(trimmed, "'"+redactedSecretPlaceholder+"'")
	return redactSensitiveText(scrubbed)
}

func sanitizeAssignmentValue(targetName, raw string, isSecretVar bool) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	if isSecretVar || ir.IsSecretEnvName(targetName) {
		return redactedSecretPlaceholder
	}
	return sanitizeExpressionOrLiteral(raw)
}

func isWidgetURLPropKey(key string) bool {
	lower := strings.ToLower(strings.TrimSpace(key))
	switch lower {
	case "src", "href", "url", "action", "poster", "endpoint", "backgroundimage":
		return true
	}
	return strings.HasSuffix(lower, "url") || strings.HasSuffix(lower, "href") || strings.HasSuffix(lower, "src")
}

// sanitizeWidgetProp applies structured field policies to widget properties:
// URL-like props strip query/userinfo/fragment, `on:*` handlers allow identifiers only,
// `in:*` bindings preserve safe variable references and redact opaque literals, and other
// allowlisted UI/design props are scrubbed for known secret patterns.
func sanitizeWidgetProp(key, val string) string {
	trimmed := strings.TrimSpace(val)
	if trimmed == "" {
		return ""
	}
	if isWidgetURLPropKey(key) {
		return sanitizeStructuredURL(trimmed)
	}
	if strings.HasPrefix(key, "on:") {
		return sanitizeIdentifierValue(trimmed)
	}
	if strings.HasPrefix(key, "in:") {
		bindingName := strings.TrimPrefix(key, "in:")
		if ir.IsSecretEnvName(bindingName) {
			return redactedSecretPlaceholder
		}
		return sanitizeExpressionOrLiteral(trimmed)
	}
	return redactSensitiveText(trimmed)
}

func sanitizeDefaultValue(name, val string) string {
	trimmed := strings.TrimSpace(val)
	if trimmed == "" {
		return ""
	}
	if ir.IsSecretEnvName(name) {
		return redactedSecretPlaceholder
	}
	if safePrimitiveDefault.MatchString(trimmed) {
		return redactSensitiveText(trimmed)
	}
	return redactedSecretPlaceholder
}

// redactSensitiveText strips inline base64 images and scrubs high-confidence secret patterns
// (PEM keys, DSNs with credentials, URL userinfo, provider tokens, JWTs, and auth headers).
func redactSensitiveText(s string) string {
	if s == "" {
		return ""
	}
	out := inlineImages.ReplaceAllString(s, "data:…")
	out = pemPrivateKeyPattern.ReplaceAllString(out, redactedSecretPlaceholder)
	out = dsnCredentialsRe.ReplaceAllString(out, "${1}://"+redactedSecretPlaceholder+"@")
	out = httpUserinfoRe.ReplaceAllString(out, "${1}"+redactedSecretPlaceholder+"@")
	for _, re := range providerKeyPatterns {
		out = re.ReplaceAllString(out, redactedSecretPlaceholder)
	}
	out = authHeaderPattern.ReplaceAllString(out, "${1} "+redactedSecretPlaceholder)
	return out
}

// redactSitePropertyValue enforces Workspace #18 visibility classification on siteProperty values.
// Non-public values are replaced with [REDACTED]; public values still pass defense-in-depth scrubbing.
func redactSitePropertyValue(name, value, rawVisibility, projectKind string) (ir.EnvVisibility, string) {
	vis := ir.NormalizeEnvVisibility(rawVisibility, name, projectKind)
	if strings.TrimSpace(value) == "" {
		return vis, ""
	}
	if vis != ir.EnvVisibilityPublic {
		return vis, redactedSecretPlaceholder
	}
	return vis, redactSensitiveText(value)
}

// redactVariableValue enforces Workspace #18 fail-closed visibility on variable values:
// only explicitly "public" variables retain values; private, secret, and unclassified variables
// are redacted so opaque literal secrets are never disclosed to external AI providers.
func redactVariableValue(name, value, rawVisibility, projectKind string) string {
	if strings.TrimSpace(value) == "" {
		return ""
	}
	if ir.NormalizeEnvVisibility(rawVisibility, name, projectKind) != ir.EnvVisibilityPublic {
		return redactedSecretPlaceholder
	}
	return redactSensitiveText(value)
}

type sanitizedFolder struct {
	ID       string `json:"id,omitempty"`
	Name     string `json:"name,omitempty"`
	ParentID string `json:"parentId,omitempty"`
}

type sanitizedAttribute struct {
	ID             string `json:"id,omitempty"`
	Name           string `json:"name,omitempty"`
	DataType       string `json:"dataType,omitempty"`
	Length         int    `json:"length,omitempty"`
	Mandatory      bool   `json:"mandatory,omitempty"`
	AutoNumber     bool   `json:"autoNumber,omitempty"`
	Unique         bool   `json:"unique,omitempty"`
	DefaultValue   string `json:"defaultValue,omitempty"`
	RefEntityID    string `json:"refEntityId,omitempty"`
	RefStructureID string `json:"refStructureId,omitempty"`
}

type sanitizedParam struct {
	ID             string `json:"id,omitempty"`
	Name           string `json:"name,omitempty"`
	DataType       string `json:"dataType,omitempty"`
	RefStructureID string `json:"refStructureId,omitempty"`
	RefEntityID    string `json:"refEntityId,omitempty"`
	DefaultValue   string `json:"defaultValue,omitempty"`
}

type sanitizedAuth struct {
	Type         string `json:"type,omitempty"`
	SecretEnv    string `json:"secretEnv,omitempty"`
	AuthActionID string `json:"authActionId,omitempty"`
}

type sanitizedOperation struct {
	ID             string `json:"id,omitempty"`
	Name           string `json:"name,omitempty"`
	Method         string `json:"method,omitempty"`
	HTTPMethod     string `json:"httpMethod,omitempty"`
	Path           string `json:"path,omitempty"`
	Route          string `json:"route,omitempty"`
	ActionID       string `json:"actionId,omitempty"`
	Role           string `json:"role,omitempty"`
	AllowAnonymous bool   `json:"allowAnonymous,omitempty"`
}

type sanitizedFlowAssignment struct {
	VariableID string `json:"variableId,omitempty"`
	Field      string `json:"field,omitempty"`
	Value      string `json:"value,omitempty"`
}

type sanitizedFlowNode struct {
	ID          string                    `json:"id,omitempty"`
	Type        string                    `json:"type,omitempty"`
	Name        string                    `json:"name,omitempty"`
	Props       map[string]string         `json:"props,omitempty"`
	Assignments []sanitizedFlowAssignment `json:"assignments,omitempty"`
}

type sanitizedFlowEdge struct {
	ID     string `json:"id,omitempty"`
	From   string `json:"from,omitempty"`
	To     string `json:"to,omitempty"`
	Label  string `json:"label,omitempty"`
	Branch string `json:"branch,omitempty"`
}

type sanitizedEvent struct {
	Name string `json:"name,omitempty"`
}

type sanitizedTestCase struct {
	Name string `json:"name,omitempty"`
}

type sanitizedElement struct {
	ID             string               `json:"id,omitempty"`
	Kind           string               `json:"kind,omitempty"`
	Name           string               `json:"name,omitempty"`
	FolderID       string               `json:"folderId,omitempty"`
	Layer          string               `json:"layer,omitempty"`
	OwnerID        string               `json:"ownerId,omitempty"`
	TargetID       string               `json:"targetId,omitempty"`
	Description    string               `json:"description,omitempty"`
	DataType       string               `json:"dataType,omitempty"`
	RefStructureID string               `json:"refStructureId,omitempty"`
	RefEntityID    string               `json:"refEntityId,omitempty"`
	Visibility     string               `json:"visibility,omitempty"`
	Value          string               `json:"value,omitempty"`
	Schema         string               `json:"schema,omitempty"`
	IsStatic       bool                 `json:"isStatic,omitempty"`
	TrackTimes     bool                 `json:"trackTimes,omitempty"`
	DeleteMode     string               `json:"deleteMode,omitempty"`
	Attributes     []sanitizedAttribute `json:"attributes,omitempty"`
	Inputs         []sanitizedParam     `json:"inputs,omitempty"`
	Outputs        []sanitizedParam     `json:"outputs,omitempty"`
	Locals         []sanitizedParam     `json:"locals,omitempty"`
	Nodes          []sanitizedFlowNode  `json:"nodes,omitempty"`
	Edges          []sanitizedFlowEdge  `json:"edges,omitempty"`
	SQL            string               `json:"sql,omitempty"`
	ReadOnly       bool                 `json:"readOnly,omitempty"`
	Schedule       string               `json:"schedule,omitempty"`
	Time           string               `json:"time,omitempty"`
	ActionID       string               `json:"actionId,omitempty"`
	Protocol       string               `json:"protocol,omitempty"`
	Address        string               `json:"address,omitempty"`
	Auth           *sanitizedAuth       `json:"auth,omitempty"`
	Operations     []sanitizedOperation `json:"operations,omitempty"`
	Route          string               `json:"route,omitempty"`
	Shell          string               `json:"shell,omitempty"`
	Handlers       map[string]string    `json:"handlers,omitempty"`
	Events         []sanitizedEvent     `json:"events,omitempty"`
	Cases          []sanitizedTestCase  `json:"cases,omitempty"`
	AssetKind      string               `json:"assetKind,omitempty"`
	FileName       string               `json:"fileName,omitempty"`
	StorageKey     string               `json:"storageKey,omitempty"`
	URL            string               `json:"url,omitempty"`
	Colors         map[string]string    `json:"colors,omitempty"`
	Fonts          map[string]string    `json:"fonts,omitempty"`
	Radius         string               `json:"radius,omitempty"`
}

type sanitizedProjectDoc struct {
	Folders  []sanitizedFolder  `json:"folders,omitempty"`
	Elements []sanitizedElement `json:"elements,omitempty"`
}

func sanitizeParams(in []sanitizedParam) []sanitizedParam {
	if len(in) == 0 {
		return nil
	}
	out := make([]sanitizedParam, len(in))
	for i, p := range in {
		if p.DefaultValue != "" {
			p.DefaultValue = sanitizeDefaultValue(p.Name, p.DefaultValue)
		}
		out[i] = p
	}
	return out
}

func isSecretElement(el sanitizedElement, projectKind string) bool {
	switch el.Kind {
	case "siteProperty", "clientVariable", "sessionVariable", "serverVariable":
		return ir.NormalizeEnvVisibility(el.Visibility, el.Name, projectKind) != ir.EnvVisibilityPublic
	default:
		return ir.IsSecretEnvName(el.Name)
	}
}

// sanitizedProjectSummary serializes project data through a strict typed allowlist DTO,
// enforcing #18 visibility classification and defense-in-depth secret redaction.
func sanitizedProjectSummary(rawData, projectKind string) string {
	var raw sanitizedProjectDoc
	if err := json.Unmarshal([]byte(rawData), &raw); err != nil {
		return ""
	}

	secretVarIDs := map[string]bool{}
	for _, el := range raw.Elements {
		if el.ID != "" && isSecretElement(el, projectKind) {
			secretVarIDs[el.ID] = true
		}
	}

	out := sanitizedProjectDoc{
		Folders: raw.Folders,
	}
	if raw.Elements != nil {
		out.Elements = make([]sanitizedElement, 0, len(raw.Elements))
	}

	for _, el := range raw.Elements {
		switch el.Kind {
		case "siteProperty":
			vis, safeVal := redactSitePropertyValue(el.Name, el.Value, el.Visibility, projectKind)
			el.Visibility = string(vis)
			el.Value = safeVal
		case "clientVariable", "sessionVariable", "serverVariable":
			el.Value = redactVariableValue(el.Name, el.Value, el.Visibility, projectKind)
		default:
			if strings.TrimSpace(el.Value) != "" {
				if ir.IsSecretEnvName(el.Name) {
					el.Value = redactedSecretPlaceholder
				} else {
					el.Value = redactSensitiveText(el.Value)
				}
			}
		}

		el.Description = redactSensitiveText(el.Description)
		el.SQL = sanitizeSQLLiterals(el.SQL)
		el.URL = sanitizeStructuredURL(el.URL)
		el.Address = sanitizeStructuredURL(el.Address)
		el.Handlers = sanitizeHandlersMap(el.Handlers)
		el.Colors = sanitizeColorMap(el.Colors)
		el.Fonts = sanitizeFontMap(el.Fonts)
		el.Radius = sanitizeRadius(el.Radius)

		for i := range el.Attributes {
			if el.Attributes[i].DefaultValue != "" {
				el.Attributes[i].DefaultValue = sanitizeDefaultValue(el.Attributes[i].Name, el.Attributes[i].DefaultValue)
			}
		}

		el.Inputs = sanitizeParams(el.Inputs)
		el.Outputs = sanitizeParams(el.Outputs)
		el.Locals = sanitizeParams(el.Locals)

		for i := range el.Nodes {
			if len(el.Nodes[i].Props) > 0 {
				cleanProps := make(map[string]string, len(el.Nodes[i].Props))
				for k, v := range el.Nodes[i].Props {
					switch {
					case k == "url" || k == "href" || k == "src":
						cleanProps[k] = sanitizeStructuredURL(v)
					case allowedFlowPropKeys[k] && !ir.IsSecretEnvName(k):
						cleanProps[k] = redactSensitiveText(v)
					default:
						cleanProps[k] = redactedSecretPlaceholder
					}
				}
				el.Nodes[i].Props = cleanProps
			}
			for j := range el.Nodes[i].Assignments {
				a := &el.Nodes[i].Assignments[j]
				if a.Value == "" {
					continue
				}
				a.Value = sanitizeAssignmentValue(a.Field, a.Value, secretVarIDs[a.VariableID])
			}
		}

		out.Elements = append(out.Elements, el)
	}

	b, err := json.Marshal(out)
	if err != nil {
		return ""
	}
	return string(b)
}
