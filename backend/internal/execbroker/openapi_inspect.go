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
	ErrPreviewStale       = errors.New("running preview revision is stale compared to latest committed source")
)

const ScalarDocsCSPHeader = "sandbox allow-scripts; default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'none'; frame-ancestors 'self'"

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

// OpenAPIContractReport captures revision-bound verification results and honestly skipped operations.
type OpenAPIContractReport struct {
	ProjectID  string                       `json:"projectId"`
	Revision   int64                        `json:"revision"`
	TreeDigest string                       `json:"treeDigest"`
	Results    []OpenAPIContractCheckResult `json:"results"`
	Skipped    []string                     `json:"skipped,omitempty"`
}

// InspectOpenAPI reads and validates the project's committed OpenAPI 3.1.0 JSON document at revision (or latest when 0).
func InspectOpenAPI(ctx context.Context, src *sourcefiles.Service, projectID string, revOpt ...int64) (OpenAPIInspection, string, error) {
	var targetRev int64
	if len(revOpt) > 0 && revOpt[0] > 0 {
		targetRev = revOpt[0]
	}
	desc, err := DescribeWorkloadAtRevision(ctx, src, projectID, targetRev)
	if err != nil {
		return OpenAPIInspection{}, "", err
	}
	if desc.OpenAPIPath == "" || (desc.WorkloadKind != "api" && desc.WorkloadKind != "fullstack") {
		return OpenAPIInspection{}, "", ErrNoOpenAPISpec
	}
	if targetRev <= 0 {
		targetRev = desc.Revision
	}
	if desc.Revision != targetRev {
		return OpenAPIInspection{}, "", fmt.Errorf("%w: revision mismatch", ErrInvalidOpenAPISpec)
	}
	file, err := src.ReadFile(ctx, projectID, desc.OpenAPIPath, targetRev)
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
		Revision:   targetRev,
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

// RunOpenAPIContractCheck verifies declared GET operations against a non-stale running preview at its exact revision.
func RunOpenAPIContractCheck(ctx context.Context, src *sourcefiles.Service, pm *PreviewManager, projectID string) (OpenAPIContractReport, error) {
	if pm == nil {
		return OpenAPIContractReport{}, ErrPreviewNotRunning
	}
	st, err := pm.Status(ctx, projectID)
	if err != nil {
		return OpenAPIContractReport{}, err
	}
	if !st.Running {
		return OpenAPIContractReport{}, ErrPreviewNotRunning
	}
	if st.Stale {
		return OpenAPIContractReport{}, fmt.Errorf("%w: running preview r%d is behind committed r%d", ErrPreviewStale, st.Revision, st.LatestRevision)
	}
	info, _, err := InspectOpenAPI(ctx, src, projectID, st.Revision)
	if err != nil {
		return OpenAPIContractReport{}, err
	}
	report := OpenAPIContractReport{
		ProjectID:  projectID,
		Revision:   st.Revision,
		TreeDigest: st.TreeDigest,
	}
	for _, op := range info.Operations {
		if op.Method != http.MethodGet || strings.Contains(op.Path, "{") {
			report.Skipped = append(report.Skipped, op.Method+" "+op.Path+" (non-GET or parameterized)")
			continue
		}
		resp, pErr := pm.ProxyHTTP(ctx, projectID, http.MethodGet, op.Path, "", nil, "")
		if pErr != nil {
			report.Results = append(report.Results, OpenAPIContractCheckResult{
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
		report.Results = append(report.Results, OpenAPIContractCheckResult{
			Path: op.Path, Method: op.Method, StatusCode: resp.StatusCode, Passed: passed, Detail: detail,
		})
	}
	// Re-verify the same running preview revision/digest remained active throughout contract verification.
	stAfter, afterErr := pm.Status(ctx, projectID)
	if afterErr != nil || !stAfter.Running || stAfter.Stale || stAfter.Revision != st.Revision || stAfter.TreeDigest != st.TreeDigest {
		return OpenAPIContractReport{}, fmt.Errorf("%w: preview changed or became stale during contract verification", ErrPreviewStale)
	}
	return report, nil
}

// RenderProjectScalarHTML renders a self-contained offline OpenAPI 3.1.0 fallback reference HTML (not Scalar CDN).
func RenderProjectScalarHTML(title, specJSON string) string {
	safeInline := strings.ReplaceAll(specJSON, "</", "<\\/")
	return fmt.Sprintf(`<!doctype html>
<html lang="en">
  <head>
    <title>%s — Offline OpenAPI 3.1 Fallback Reference (not Scalar)</title>
    <meta charset="utf-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
    <style>body{font-family:system-ui,sans-serif;max-width:860px;margin:2rem auto;padding:0 1rem;background:#0f172a;color:#e2e8f0}code{background:#1e293b;padding:2px 6px;border-radius:4px}.op{border:1px solid #334155;border-radius:8px;padding:.75rem;margin:.5rem 0}</style>
  </head>
  <body>
    <div id="app"></div>
    <script>
      (function(){
        var spec = %s;
        var root = document.getElementById('app');
        var h = document.createElement('h1');
        h.textContent = (spec.info && spec.info.title ? spec.info.title : 'OpenAPI') + ' (' + (spec.openapi || '3.1.0') + ')';
        root.appendChild(h);
        Object.entries(spec.paths || {}).forEach(function(pair){
          var p = pair[0], methods = pair[1] || {};
          Object.entries(methods).forEach(function(mp){
            var d = document.createElement('div'); d.className = 'op';
            d.innerHTML = '<strong>' + mp[0].toUpperCase() + '</strong> <code>' + p + '</code> — ' + ((mp[1] && mp[1].summary) || '');
            root.appendChild(d);
          });
        });
      })();
    </script>
  </body>
</html>`, html.EscapeString(title), safeInline)
}
