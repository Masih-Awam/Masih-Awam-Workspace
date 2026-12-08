package httpapi

import (
	"encoding/json"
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
	authHeaderPattern = regexp.MustCompile(`(?i)\b(Bearer|Basic)\s+[A-Za-z0-9._~+/-]{16,}=*`)
)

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

// redactVariableValue scrubs client/session/server variable values when visibility is non-public
// or when the variable name matches secret-naming heuristics.
func redactVariableValue(name, value, rawVisibility, projectKind string) string {
	if strings.TrimSpace(value) == "" {
		return ""
	}
	if strings.TrimSpace(rawVisibility) != "" {
		if ir.NormalizeEnvVisibility(rawVisibility, name, projectKind) != ir.EnvVisibilityPublic {
			return redactedSecretPlaceholder
		}
	} else if ir.IsSecretEnvName(name) {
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
			if ir.IsSecretEnvName(p.Name) {
				p.DefaultValue = redactedSecretPlaceholder
			} else {
				p.DefaultValue = redactSensitiveText(p.DefaultValue)
			}
		}
		out[i] = p
	}
	return out
}

func isSecretElement(el sanitizedElement, projectKind string) bool {
	switch el.Kind {
	case "siteProperty":
		return ir.NormalizeEnvVisibility(el.Visibility, el.Name, projectKind) != ir.EnvVisibilityPublic
	case "clientVariable", "sessionVariable", "serverVariable":
		if strings.TrimSpace(el.Visibility) != "" {
			return ir.NormalizeEnvVisibility(el.Visibility, el.Name, projectKind) != ir.EnvVisibilityPublic
		}
		return ir.IsSecretEnvName(el.Name)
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
		el.SQL = redactSensitiveText(el.SQL)
		el.URL = redactSensitiveText(el.URL)

		for i := range el.Attributes {
			if el.Attributes[i].DefaultValue != "" {
				if ir.IsSecretEnvName(el.Attributes[i].Name) {
					el.Attributes[i].DefaultValue = redactedSecretPlaceholder
				} else {
					el.Attributes[i].DefaultValue = redactSensitiveText(el.Attributes[i].DefaultValue)
				}
			}
		}

		el.Inputs = sanitizeParams(el.Inputs)
		el.Outputs = sanitizeParams(el.Outputs)
		el.Locals = sanitizeParams(el.Locals)

		for i := range el.Nodes {
			if len(el.Nodes[i].Props) > 0 {
				cleanProps := make(map[string]string, len(el.Nodes[i].Props))
				for k, v := range el.Nodes[i].Props {
					if ir.IsSecretEnvName(k) {
						cleanProps[k] = redactedSecretPlaceholder
					} else {
						cleanProps[k] = redactSensitiveText(v)
					}
				}
				el.Nodes[i].Props = cleanProps
			}
			for j := range el.Nodes[i].Assignments {
				a := &el.Nodes[i].Assignments[j]
				if a.Value == "" {
					continue
				}
				if secretVarIDs[a.VariableID] || ir.IsSecretEnvName(a.Field) {
					a.Value = redactedSecretPlaceholder
				} else {
					a.Value = redactSensitiveText(a.Value)
				}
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
