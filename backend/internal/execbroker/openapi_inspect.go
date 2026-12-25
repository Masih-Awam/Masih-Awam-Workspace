package execbroker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

var (
	ErrNoOpenAPISpec      = errors.New("project has no OpenAPI specification for this workload")
	ErrInvalidOpenAPISpec = errors.New("invalid OpenAPI 3.1.0 specification")
)

const ScalarDocsCSPHeader = "sandbox allow-scripts; default-src 'none'; script-src 'unsafe-inline' https://cdn.jsdelivr.net/npm/@scalar/api-reference; style-src 'unsafe-inline' https://cdn.jsdelivr.net/npm/@scalar/api-reference; connect-src 'none'; frame-ancestors 'self'"

// OpenAPIOperation summarizes one path+method from an OpenAPI 3.1.0 specification.
type OpenAPIOperation struct {
	Path             string   `json:"path"`
	Method           string   `json:"method"`
	Summary          string   `json:"summary,omitempty"`
	ExpectedStatuses []string `json:"expectedStatuses,omitempty"`
	HasRFC9457       bool     `json:"hasRfc9457"`
}

// OpenAPIInspection summarizes parsed OpenAPI 3.1.0 metadata for a High-Code API/full-stack project.
type OpenAPIInspection struct {
	ProjectID  string             `json:"projectId"`
	Revision   int64              `json:"revision"`
	TreeDigest string             `json:"treeDigest"`
	SpecPath   string             `json:"specPath"`
	OpenAPI    string             `json:"openapi"`
	Title      string             `json:"title"`
	Version    string             `json:"version"`
	Operations []OpenAPIOperation `json:"operations"`
	HasRFC9457 bool               `json:"hasRfc9457"`
	DocsURL    string             `json:"docsUrl"`
	SpecURL    string             `json:"specUrl"`
}

// OpenAPIContractCheckResult captures one endpoint assertion against the running isolated preview.
type OpenAPIContractCheckResult struct {
	Path       string `json:"path"`
	Method     string `json:"method"`
	StatusCode int    `json:"statusCode"`
	Passed     bool   `json:"passed"`
	Detail     string `json:"detail,omitempty"`
}

// InspectOpenAPI reads and validates the project's committed OpenAPI 3.1.0 JSON document at the same revision.
func InspectOpenAPI(ctx context.Context, src *sourcefiles.Service, projectID string) (OpenAPIInspection, string, error) {
	desc, err := DescribeWorkload(ctx, src, projectID)
	if err != nil {
		return OpenAPIInspection{}, "", err
	}
	if desc.OpenAPIPath == "" || (desc.WorkloadKind != "api" && desc.WorkloadKind != "fullstack") {
		return OpenAPIInspection{}, "", ErrNoOpenAPISpec
	}
	file, err := src.ReadFile(ctx, projectID, desc.OpenAPIPath, desc.Revision)
	if err != nil {
		return OpenAPIInspection{}, "", err
	}
	var doc struct {
		OpenAPI string `json:"openapi"`
		Info    struct {
			Title   string `json:"title"`
			Version string `json:"version"`
		} `json:"info"`
		Paths map[string]map[string]struct {
			Summary   string `json:"summary"`
			Responses map[string]struct {
				Content map[string]any `json:"content"`
			} `json:"responses"`
		} `json:"paths"`
	}
	if err := json.Unmarshal([]byte(file.Content), &doc); err != nil {
		return OpenAPIInspection{}, "", fmt.Errorf("%w: %v", ErrInvalidOpenAPISpec, err)
	}
	if !strings.HasPrefix(strings.TrimSpace(doc.OpenAPI), "3.1.") {
		return OpenAPIInspection{}, "", fmt.Errorf("%w: openapi field must be 3.1.x, got %q", ErrInvalidOpenAPISpec, doc.OpenAPI)
	}
	if strings.TrimSpace(doc.Info.Title) == "" || len(doc.Paths) == 0 {
		return OpenAPIInspection{}, "", fmt.Errorf("%w: info.title and non-empty paths are required", ErrInvalidOpenAPISpec)
	}

	var ops []OpenAPIOperation
	anyRFC9457 := false
	for p, methods := range doc.Paths {
		for m, op := range methods {
			hasProb := false
			var statuses []string
			for code, r := range op.Responses {
				statuses = append(statuses, code)
				if _, ok := r.Content["application/problem+json"]; ok {
					hasProb = true
					anyRFC9457 = true
				}
			}
			sort.Strings(statuses)
			ops = append(ops, OpenAPIOperation{
				Path:             p,
				Method:           strings.ToUpper(m),
				Summary:          op.Summary,
				ExpectedStatuses: statuses,
				HasRFC9457:       hasProb,
			})
		}
	}
	sort.Slice(ops, func(i, j int) bool {
		if ops[i].Path == ops[j].Path {
			return ops[i].Method < ops[j].Method
		}
		return ops[i].Path < ops[j].Path
	})
	return OpenAPIInspection{
		ProjectID:  projectID,
		Revision:   desc.Revision,
		TreeDigest: desc.TreeDigest,
		SpecPath:   desc.OpenAPIPath,
		OpenAPI:    doc.OpenAPI,
		Title:      doc.Info.Title,
		Version:    doc.Info.Version,
		Operations: ops,
		HasRFC9457: anyRFC9457,
		DocsURL:    "/api/v1/projects/" + projectID + "/ide/openapi/docs",
		SpecURL:    "/api/v1/projects/" + projectID + "/ide/openapi/spec",
	}, file.Content, nil
}

// RunOpenAPIContractCheck executes bounded GET requests against declared GET operations on the running preview.
func RunOpenAPIContractCheck(ctx context.Context, src *sourcefiles.Service, pm *PreviewManager, projectID string) ([]OpenAPIContractCheckResult, error) {
	if pm == nil {
		return nil, ErrPreviewNotRunning
	}
	info, _, err := InspectOpenAPI(ctx, src, projectID)
	if err != nil {
		return nil, err
	}
	var results []OpenAPIContractCheckResult
	for _, op := range info.Operations {
		if op.Method != http.MethodGet || strings.Contains(op.Path, "{") {
			continue
		}
		resp, pErr := pm.ProxyHTTP(ctx, projectID, http.MethodGet, op.Path, "", nil, "")
		if pErr != nil {
			results = append(results, OpenAPIContractCheckResult{
				Path: op.Path, Method: op.Method, Passed: false, Detail: pErr.Error(),
			})
			continue
		}
		codeStr := strconv.Itoa(resp.StatusCode)
		statusMatch := len(op.ExpectedStatuses) == 0
		for _, s := range op.ExpectedStatuses {
			if s == codeStr {
				statusMatch = true
				break
			}
		}
		probOK := !op.HasRFC9457 || strings.Contains(strings.ToLower(resp.ContentType), "application/problem+json")
		passed := statusMatch && probOK
		detail := fmt.Sprintf("HTTP %d (%s)", resp.StatusCode, resp.ContentType)
		results = append(results, OpenAPIContractCheckResult{
			Path: op.Path, Method: op.Method, StatusCode: resp.StatusCode, Passed: passed, Detail: detail,
		})
	}
	return results, nil
}

// RenderProjectScalarHTML renders Scalar API Reference HTML with inline OpenAPI 3.1.0 content for opaque-origin sandboxing.
func RenderProjectScalarHTML(title, specJSON string) string {
	safeInline := strings.ReplaceAll(specJSON, "</", "<\\/")
	return fmt.Sprintf(`<!doctype html>
<html lang="en">
  <head>
    <title>%s — OpenAPI Reference</title>
    <meta charset="utf-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
  </head>
  <body>
    <div id="app"></div>
    <script src="https://cdn.jsdelivr.net/npm/@scalar/api-reference"></script>
    <script>
      Scalar.createApiReference('#app', {
        content: %s,
        showDeveloperTools: 'never',
        theme: 'default',
      })
    </script>
  </body>
</html>`, html.EscapeString(title), safeInline)
}
