package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdeps"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

type dependencyGraphInput struct {
	ProjectID string `json:"projectId" jsonschema:"The unique project identifier"`
	Revision  int64  `json:"revision,omitempty" jsonschema:"Optional explicit committed source revision (defaults to current High-Code revision)"`
	RootID    string `json:"rootId,omitempty" jsonschema:"Optional dependency root identifier"`
	NodeID    string `json:"nodeId,omitempty" jsonschema:"Optional dependency instance id to focus a bounded neighborhood"`
	Depth     int    `json:"depth,omitempty" jsonschema:"Neighborhood depth when nodeId is set (default 2; max 6)"`
	Filter    string `json:"filter,omitempty" jsonschema:"Optional list filter: direct, transitive, findings, unresolved"`
	Query     string `json:"query,omitempty" jsonschema:"Optional package/version/root search text"`
	Cursor    int    `json:"cursor,omitempty" jsonschema:"Optional list offset (max 200 records per page)"`
}

type dependencyExplainInput struct {
	ProjectID string `json:"projectId" jsonschema:"The unique project identifier"`
	Revision  int64  `json:"revision,omitempty" jsonschema:"Optional explicit committed source revision"`
	NodeID    string `json:"nodeId" jsonschema:"Dependency instance id from the normalized graph"`
}

type dependencyAuditInput struct {
	ProjectID   string                     `json:"projectId" jsonschema:"The unique project identifier"`
	Action      string                     `json:"action,omitempty" jsonschema:"start or status (default status when auditId is supplied)"`
	AuditID     string                     `json:"auditId,omitempty" jsonschema:"Audit operation id for status"`
	ConsentID   string                     `json:"consentId,omitempty" jsonschema:"Required for action=start: user-approved server-side consent id created in the Workspace Dependencies dialog for this exact project, actor, snapshot and approved coordinate scope. confirm=true alone is insufficient."`
	Revision    int64                      `json:"revision,omitempty" jsonschema:"Optional explicit committed source revision; must match the approved consent record when starting a scan"`
	RootID      string                     `json:"rootId,omitempty" jsonschema:"Optional dependency root; must match the approved consent record when starting a scan"`
	Coordinates []projectdeps.PackageCoord `json:"coordinates,omitempty" jsonschema:"Must be omitted when starting from a consent record; approved coordinates are bound server-side and cannot be widened or changed"`
	Confirm     bool                       `json:"confirm,omitempty" jsonschema:"Must be true together with a valid user-approved consentId to send the approved public coordinates to api.osv.dev"`
}

type dependencyDiffInput struct {
	ProjectID    string `json:"projectId" jsonschema:"The unique project identifier"`
	FromRevision int64  `json:"fromRevision" jsonschema:"Older explicit committed source revision"`
	ToRevision   int64  `json:"toRevision" jsonschema:"Newer explicit committed source revision"`
	RootID       string `json:"rootId,omitempty" jsonschema:"Optional dependency root identifier"`
}

type dependencyEvidenceInput struct {
	ProjectID     string                     `json:"projectId" jsonschema:"The unique project identifier"`
	SchemaVersion string                     `json:"schemaVersion" jsonschema:"Evidence schema version (1)"`
	Revision      int64                      `json:"revision" jsonschema:"Exact committed source revision"`
	TreeDigest    string                     `json:"treeDigest" jsonschema:"Exact source tree digest for the revision"`
	ManifestPath  string                     `json:"manifestPath" jsonschema:"Project-relative go.mod or Cargo.toml path"`
	Ecosystem     string                     `json:"ecosystem" jsonschema:"go or cargo"`
	CapturedAt    string                     `json:"capturedAt,omitempty" jsonschema:"RFC 3339 UTC capture timestamp"`
	Collector     projectdeps.ToolInfo       `json:"collector" jsonschema:"Collector/tool metadata"`
	Command       projectdeps.CommandInfo    `json:"command" jsonschema:"Informational command label and arguments (never executed by Workspace)"`
	Configuration map[string]any             `json:"configuration,omitempty" jsonschema:"Sanitized configuration (GOOS/GOARCH, target, features, moduleSource, publicRegistry)"`
	OutputDigest  string                     `json:"outputDigest,omitempty" jsonschema:"SHA-256 of the agent-owned tool output"`
	Go            *projectdeps.GoEvidence    `json:"go,omitempty" jsonschema:"go list -m -json all + go mod graph structured evidence"`
	Cargo         *projectdeps.CargoEvidence `json:"cargo,omitempty" jsonschema:"cargo metadata --format-version 1 structured evidence"`
}

func dependencyToolErr(err error) error {
	var pdErr *projectdeps.Error
	if errors.As(err, &pdErr) {
		return fmt.Errorf("%s: %s", pdErr.Code, pdErr.Detail)
	}
	return err
}

func lowCodeReportMap(rep toolchain.DependencyAuditReport) map[string]any {
	raw, _ := json.Marshal(rep)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return out
}

func registerDependencyTools(s *mcp.Server, deps Dependencies) {
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}
	mcp.AddTool(s, &mcp.Tool{
		Name:  "project_dependency_graph",
		Title: "Inspect Project Dependency Graph & Vulnerabilities",
		Description: "Read-only dependency inspection. Low-Code: returns the legacy npm dependency graph and audit report; fix Low-Code vulnerabilities with project_update_settings(dependencyOverrides) only when the project is Low-Code. " +
			"High-Code: returns the revision-bound normalized canonical source graph (npm package-lock/shrinkwrap, Cargo.lock, Go declared inventory + agent evidence), completeness, diagnostics, and latest audit summary; never edits source and never scans the network. " +
			"For High-Code remediation edit canonical manifests and lockfiles through source_checkout/source_apply_changeset, submit resolution evidence via source_dependency_evidence_submit, and never use dependencyOverrides.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in dependencyGraphInput) (*mcp.CallToolResult, map[string]any, error) {
		p, err := loadValidProject(ctx, deps.Projects, in.ProjectID)
		if err != nil {
			return nil, nil, actionableErr(err)
		}
		if domain.NormalizeAuthoringMode(p.AuthoringMode) != domain.AuthoringModeHighCode {
			if deps.AuditDependencies == nil {
				return nil, map[string]any{"ok": false, "error": "Dependency audit is not configured."}, nil
			}
			rep, err := deps.AuditDependencies(ctx, in.ProjectID)
			if err != nil {
				return nil, nil, actionableErr(err)
			}
			return nil, lowCodeReportMap(rep), nil
		}
		if deps.ProjectDeps == nil {
			return nil, nil, errors.New("dependency service is not configured")
		}
		g, err := deps.ProjectDeps.Build(ctx, p.ID, p.AuthoringMode, in.Revision)
		if err != nil {
			return nil, nil, dependencyToolErr(err)
		}
		rootID := strings.TrimSpace(in.RootID)
		deps.ProjectDeps.AttachAuditForRoot(&g, rootID)
		list, total, hasMore := projectdeps.ListNodes(g, rootID, in.Query, in.Filter, in.Cursor)
		page := projectdeps.GraphPage(g, rootID, in.NodeID, in.Depth, 1)
		consent := projectdeps.ConsentPreview(g, rootID)
		out := map[string]any{}
		raw, _ := json.Marshal(page)
		_ = json.Unmarshal(raw, &out)
		out["list"] = list
		out["listTotal"] = total
		out["listHasMore"] = hasMore
		if hasMore {
			out["listNextCursor"] = in.Cursor + len(list)
		}
		out["consentPreview"] = consent
		return nil, out, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_dependency_explain",
		Title:       "Explain High-Code Dependency Instance",
		Description: "Read-only: explain one dependency instance in a High-Code project revision, including immediate parents/children, bounded root-to-instance paths, and reverse dependent impact paths.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in dependencyExplainInput) (*mcp.CallToolResult, projectdeps.Explain, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, projectdeps.Explain{}, err
		}
		if deps.ProjectDeps == nil {
			return nil, projectdeps.Explain{}, errors.New("dependency service is not configured")
		}
		explain, err := deps.ProjectDeps.Explain(ctx, p.ID, p.AuthoringMode, in.Revision, in.NodeID)
		if err != nil {
			return nil, projectdeps.Explain{}, dependencyToolErr(err)
		}
		return nil, explain, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_dependency_audit",
		Title:       "Run Or Inspect High-Code OSV Dependency Audit",
		Description: "Explicit opt-in OSV vulnerability audit for High-Code public package coordinates. action=start is available only on the authenticated Streamable HTTP MCP endpoint and requires a user-approved server-side consentId (created in the Workspace Dependencies dialog for the authenticated actor, project, exact snapshot/evidence and approved coordinate scope) plus confirm=true; confirm=true alone is rejected and cannot widen the approved scope. Local stdio MCP fails closed for action=start because it has no authenticated user identity or shared consent store. Only approved exact public ecosystem/name/version coordinates are sent to api.osv.dev; action=status reads a stored audit by auditId without network access. No source files or credentials are sent.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in dependencyAuditInput) (*mcp.CallToolResult, projectdeps.AuditRecord, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, projectdeps.AuditRecord{}, err
		}
		if deps.ProjectDeps == nil {
			return nil, projectdeps.AuditRecord{}, errors.New("dependency service is not configured")
		}
		action := strings.ToLower(strings.TrimSpace(in.Action))
		if action == "" {
			if strings.TrimSpace(in.AuditID) != "" {
				action = "status"
			} else {
				action = "start"
			}
		}
		switch action {
		case "status":
			rec, err := deps.ProjectDeps.GetAudit(p.ID, in.AuditID)
			if err != nil {
				return nil, projectdeps.AuditRecord{}, dependencyToolErr(err)
			}
			return nil, rec, nil
		case "start":
			actorID := ""
			if scope, ok := AuthScopeFromContext(ctx); ok {
				actorID = strings.TrimSpace(scope.UserID)
			}
			if actorID == "" {
				return nil, projectdeps.AuditRecord{}, dependencyToolErr(&projectdeps.Error{
					Code:   "consent_required",
					Detail: "Approved OSV scans require an authenticated user identity and shared server-side consent record. Local stdio MCP cannot provide user approval; use action=status for read-only audit inspection or start approved scans through authenticated Streamable HTTP MCP after approval in the Workspace Dependencies dialog.",
					Status: 403,
				})
			}
			rec, err := deps.ProjectDeps.StartAudit(ctx, actorID, p.ID, p.AuthoringMode, projectdeps.AuditRequest{
				ConsentID: in.ConsentID, Revision: in.Revision, RootID: strings.TrimSpace(in.RootID), Coordinates: in.Coordinates, Confirm: in.Confirm,
			})
			if err != nil {
				return nil, projectdeps.AuditRecord{}, dependencyToolErr(err)
			}
			return nil, rec, nil
		default:
			return nil, projectdeps.AuditRecord{}, errors.New("invalid action: use start or status")
		}
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_dependency_diff",
		Title:       "Diff High-Code Dependency Graphs Across Revisions",
		Description: "Read-only: compare normalized dependency graphs between two explicit High-Code source revisions, including added/removed/changed/unknown instances, edge changes, and audit comparisons only when comparable.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in dependencyDiffInput) (*mcp.CallToolResult, projectdeps.RevisionDiff, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, projectdeps.RevisionDiff{}, err
		}
		if deps.ProjectDeps == nil {
			return nil, projectdeps.RevisionDiff{}, errors.New("dependency service is not configured")
		}
		diff, err := deps.ProjectDeps.Diff(ctx, p.ID, p.AuthoringMode, in.FromRevision, in.ToRevision, in.RootID)
		if err != nil {
			return nil, projectdeps.RevisionDiff{}, dependencyToolErr(err)
		}
		return nil, diff, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_dependency_evidence_submit",
		Title:       "Submit Revision-Bound Dependency Resolution Evidence",
		Description: "Validate and store AGENT_REPORTED resolution evidence for an exact High-Code revision: Go selected module list + module graph (go list -m -json all, go mod graph) or Cargo metadata resolve graph. Metadata only; never mutates source, never executes commands, never elevates assurance to TRUSTED_VERIFIED.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in dependencyEvidenceInput) (*mcp.CallToolResult, projectdeps.EvidenceSummary, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, projectdeps.EvidenceSummary{}, err
		}
		if deps.ProjectDeps == nil {
			return nil, projectdeps.EvidenceSummary{}, errors.New("dependency service is not configured")
		}
		summary, err := deps.ProjectDeps.StoreEvidence(ctx, p.ID, projectdeps.EvidenceSubmission{
			SchemaVersion: in.SchemaVersion, ProjectID: p.ID, Revision: in.Revision, TreeDigest: in.TreeDigest,
			ManifestPath: in.ManifestPath, Ecosystem: in.Ecosystem, CapturedAt: in.CapturedAt,
			Collector: in.Collector, Command: in.Command, Configuration: in.Configuration,
			OutputDigest: in.OutputDigest, Go: in.Go, Cargo: in.Cargo,
		})
		if err != nil {
			return nil, projectdeps.EvidenceSummary{}, dependencyToolErr(err)
		}
		return nil, summary, nil
	})
}
