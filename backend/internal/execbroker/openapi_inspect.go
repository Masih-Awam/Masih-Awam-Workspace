package execbroker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"sort"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

var ErrNoOpenAPISpec = errors.New("project has no OpenAPI specification for this workload")

// OpenAPIOperation summarizes one path+method from an OpenAPI 3.1.0 specification.
type OpenAPIOperation struct {
	Path      string `json:"path"`
	Method    string `json:"method"`
	Summary   string `json:"summary,omitempty"`
	HasRFC9457 bool  `json:"hasRfc9457"`
}

// OpenAPIInspection summarizes parsed OpenAPI 3.1.0 metadata for a High-Code API/full-stack project.
type OpenAPIInspection struct {
	ProjectID   string             `json:"projectId"`
	SpecPath    string             `json:"specPath"`
	OpenAPI     string             `json:"openapi"`
	Title       string             `json:"title"`
	Version     string             `json:"version"`
	Operations  []OpenAPIOperation `json:"operations"`
	HasRFC9457  bool               `json:"hasRfc9457"`
	DocsURL     string             `json:"docsUrl"`
	SpecURL     string             `json:"specUrl"`
}

// InspectOpenAPI reads and validates the project's committed OpenAPI JSON document.
func InspectOpenAPI(ctx context.Context, src *sourcefiles.Service, projectID string) (OpenAPIInspection, string, error) {
	desc, err := DescribeWorkload(ctx, src, projectID)
	if err != nil {
		return OpenAPIInspection{}, "", err
	}
	if desc.OpenAPIPath == "" || (desc.WorkloadKind != "api" && desc.WorkloadKind != "fullstack") {
		return OpenAPIInspection{}, "", ErrNoOpenAPISpec
	}
	file, err := src.ReadFile(ctx, projectID, desc.OpenAPIPath, 0)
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
		return OpenAPIInspection{}, "", fmt.Errorf("invalid OpenAPI JSON: %w", err)
	}
	var ops []OpenAPIOperation
	anyRFC9457 := false
	for p, methods := range doc.Paths {
		for m, op := range methods {
			hasProb := false
			for _, r := range op.Responses {
				if _, ok := r.Content["application/problem+json"]; ok {
					hasProb = true
					anyRFC9457 = true
				}
			}
			ops = append(ops, OpenAPIOperation{
				Path:       p,
				Method:     strings.ToUpper(m),
				Summary:    op.Summary,
				HasRFC9457: hasProb,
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

// RenderProjectScalarHTML renders Scalar API Reference HTML bound to the project's committed OpenAPI spec.
func RenderProjectScalarHTML(projectID, title string) string {
	specURL := "/api/v1/projects/" + html.EscapeString(projectID) + "/ide/openapi/spec"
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
        url: '%s',
        showDeveloperTools: 'never',
        theme: 'default',
      })
    </script>
  </body>
</html>`, html.EscapeString(title), specURL)
}
