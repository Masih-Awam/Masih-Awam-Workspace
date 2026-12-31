// Package mcpserver exposes Masih Awam Workspace's canonical Studio engine over the
// official Model Context Protocol (stdio and Streamable HTTP transports).
package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/execbroker"
	githubsvc "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/github"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/governance"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdeps"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

// atomicProjectStore is optionally implemented by stores (such as *store.FileProjectStore)
// that serialize read-modify-write mutations under an exclusive cross-process lock.
type atomicProjectStore interface {
	MutateProject(ctx context.Context, id string, expectedVersion *int64, fn func(current domain.Project) (domain.Project, error)) (domain.Project, int64, error)
}

// ProjectStore defines the persistence operations required by the MCP server.
type ProjectStore interface {
	ListProjects(ctx context.Context) ([]domain.Project, error)
	ProjectByID(ctx context.Context, id string) (*domain.Project, error)
	CreateProject(ctx context.Context, p *domain.Project) error
	SaveProject(ctx context.Context, p *domain.Project) error
	DeleteProject(ctx context.Context, id string) error
}

// ScreenshotRequest configures a headless browser capture of a project's standalone preview.
type ScreenshotRequest struct {
	Project  domain.Project
	ScreenID string
	Width    int
	Height   int
	FullPage bool
}

// ScreenshotFunc renders a project screen and returns PNG bytes.
type ScreenshotFunc func(ctx context.Context, req ScreenshotRequest) ([]byte, error)

// ReferenceScreenshotRequest configures a headless browser capture of a public HTTPS reference URL.
type ReferenceScreenshotRequest struct {
	URL             string
	Width           int
	Height          int
	FullPage        bool
	ScrollY         int
	DismissOverlays bool
}

// ReferenceScreenshotFunc renders a public HTTPS URL and returns PNG bytes.
type ReferenceScreenshotFunc func(ctx context.Context, req ReferenceScreenshotRequest) ([]byte, error)

// ReferenceInspectFunc inspects a public HTTPS URL in headless Chromium and summarizes its sections, media, and interactions.
type ReferenceInspectFunc func(ctx context.Context, targetURL string) (map[string]any, error)

// PublishStep reports a single build, lint, test, or browser verification step from 1-Click Publish.
type PublishStep struct {
	Name       string `json:"name"`
	OK         bool   `json:"ok"`
	Warning    bool   `json:"warning,omitempty"`
	DurationMs int64  `json:"durationMs"`
	Output     string `json:"output,omitempty"`
}

// PublishResult holds the outcome of running the real 1-Click Publish pipeline for a project.
type PublishResult struct {
	OK                  bool                 `json:"ok"`
	Verified            bool                 `json:"verified"`
	PublishReady        bool                 `json:"publishReady"`
	Stale               bool                 `json:"stale,omitempty"`
	VerificationStatus  string               `json:"verificationStatus"`
	SnapshotDigest      string               `json:"snapshotDigest,omitempty"`
	ArtifactDigest      string               `json:"artifactDigest,omitempty"`
	GeneratedFilesCount int                  `json:"generatedFilesCount"`
	CoveragePercent     float64              `json:"coveragePercent"`
	CoverageWarning     string               `json:"coverageWarning,omitempty"`
	Checks              []PublishCheckResult `json:"checks,omitempty"`
	Steps               []PublishStep        `json:"steps,omitempty"`
	BrowserErrors       []string             `json:"browserErrors,omitempty"`
	Diagnostics         []studio.Diagnostic  `json:"diagnostics,omitempty"`
	MissingAssets       []string             `json:"missingAssets,omitempty"`
	Message             string               `json:"message,omitempty"`
}

// PublishFunc runs codegen, sandbox verification, and artifact packaging for 1-Click Publish.
type PublishFunc func(ctx context.Context, projectID string) (PublishResult, error)

// DependencyAuditFunc builds a project's dependency graph and runs npm audit.
type DependencyAuditFunc func(ctx context.Context, projectID string) (toolchain.DependencyAuditReport, error)

// Dependencies wires storage, event broadcasting, and build metadata into the MCP server.
type Dependencies struct {
	Projects            ProjectStore
	Events              *studio.EventBus
	ProjectsDir         string
	SourceFiles         *sourcefiles.Service
	ExecBroker          *execbroker.Broker
	LSPManager          *execbroker.LSPManager
	Grants              *execbroker.GrantStore
	PreviewManager      *execbroker.PreviewManager
	Annotations         *execbroker.AnnotationStore
	MediaManager        *execbroker.MediaManager
	ArtifactRegistry    *execbroker.ArtifactRegistry
	VerifyService       *execbroker.VerifyService
	GitHub              *githubsvc.Service
	GitHubGrants        *execbroker.GitHubGrantStore
	Governance          *governance.Service
	EnforceGovernance   bool
	Version             string
	Screenshot          ScreenshotFunc
	ReferenceScreenshot ReferenceScreenshotFunc
	ReferenceInspect    ReferenceInspectFunc
	Publish             PublishFunc
	AuditDependencies   DependencyAuditFunc
	ProjectDeps         *projectdeps.Service
}
type emptyInput struct{}
type projectIDInput struct {
	ProjectID string `json:"projectId" jsonschema:"The unique project identifier"`
}
type getElementInput struct {
	ProjectID string `json:"projectId" jsonschema:"The unique project identifier"`
	ElementID string `json:"elementId" jsonschema:"The element identifier inside the project"`
}

type projectSummary struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	StackID   string `json:"stackId"`
	Version   int64  `json:"version"`
	UpdatedAt string `json:"updatedAt"`
}

type listProjectsOutput struct {
	Projects []projectSummary `json:"projects"`
}

type createProjectOutput struct {
	Project          projectSummary `json:"project"`
	NextRequiredStep string         `json:"nextRequiredStep"`
}

type updateSettingsInput struct {
	ProjectID           string            `json:"projectId" jsonschema:"The unique project identifier"`
	ExpectedVersion     *int64            `json:"expectedVersion,omitempty" jsonschema:"Optional OCC version for safe concurrent edits"`
	Name                *string           `json:"name,omitempty" jsonschema:"Updated project display name"`
	Description         *string           `json:"description,omitempty" jsonschema:"Updated project description"`
	ColorID             *string           `json:"colorId,omitempty" jsonschema:"Project badge color (amber, blue, green, rose, teal, slate)"`
	Schemas             []string          `json:"schemas,omitempty" jsonschema:"PostgreSQL schema names"`
	Database            map[string]any    `json:"database,omitempty" jsonschema:"Database connection configuration (engine, host, port, database, schema, username, ssl)"`
	FontStylesheets     []string          `json:"fontStylesheets,omitempty" jsonschema:"Google Fonts stylesheet URLs"`
	PrototypeCSS        *string           `json:"prototypeCss,omitempty" jsonschema:"Custom CSS rules"`
	MotionScript        *string           `json:"motionScript,omitempty" jsonschema:"Optional motion choreography script"`
	DependencyOverrides map[string]string `json:"dependencyOverrides,omitempty" jsonschema:"Optional package.json overrides map (e.g. {\"cookie\": \"^1.0.2\"}) to resolve transitive vulnerabilities"`
}

type manageFoldersInput struct {
	ProjectID       string `json:"projectId" jsonschema:"The unique project identifier"`
	ExpectedVersion *int64 `json:"expectedVersion,omitempty" jsonschema:"Optional OCC version for safe concurrent edits"`
	Action          string `json:"action" jsonschema:"Folder action: create, rename, or delete"`
	FolderID        string `json:"folderId,omitempty" jsonschema:"Folder ID (required for rename/delete, optional for create)"`
	Scope           string `json:"scope,omitempty" jsonschema:"Folder section scope (required for create, e.g. interface, logic, data, repository)"`
	ParentID        string `json:"parentId,omitempty" jsonschema:"Optional parent folder ID (max 2 levels deep)"`
	Name            string `json:"name,omitempty" jsonschema:"Folder display name (required for create/rename)"`
}

type manageImportsInput struct {
	ProjectID       string `json:"projectId" jsonschema:"The unique project identifier"`
	ExpectedVersion *int64 `json:"expectedVersion,omitempty" jsonschema:"Optional OCC version for safe concurrent edits"`
	Action          string `json:"action" jsonschema:"Import action: add_table, remove_table, add_service, or remove_service"`
	SourceProjectID string `json:"sourceProjectId" jsonschema:"ID of the source Database or Backend project"`
	TargetID        string `json:"targetId" jsonschema:"Entity ID or Exposed Service ID to import/remove"`
	FolderID        string `json:"folderId,omitempty" jsonschema:"Optional target folder ID for table imports"`
}

type deleteElementInput struct {
	ProjectID       string `json:"projectId" jsonschema:"The unique project identifier"`
	ElementID       string `json:"elementId" jsonschema:"The element ID to remove from the project"`
	ExpectedVersion *int64 `json:"expectedVersion,omitempty" jsonschema:"Optional OCC version for safe concurrent edits"`
}

type deleteProjectInput struct {
	ProjectID string `json:"projectId" jsonschema:"The unique project identifier"`
	Confirm   bool   `json:"confirm" jsonschema:"Must be true to permanently delete the project"`
}

const publishGateReminder = "DEVELOPMENT HANDOFF: Run project_validate (0 errors, 0 warnings), run focused risk-based checks (0 warnings/errors) in agent-owned compute (using project_export_generated_source for Low-Code or source_checkout for High-Code), and submit revision-bound evidence via project_report_submit + project_development_status. Numerical coverage is optional diagnostic metadata. Publishing is MANUAL-ONLY: NEVER call project_verify_publish or source_verify automatically; run them only when the user explicitly requests publication."

type mutationOutput struct {
	ProjectID       string              `json:"projectId"`
	Version         int64               `json:"version"`
	Status          string              `json:"status"`
	PublishGate     string              `json:"publishGate,omitempty"`
	DiagnosticCount int                 `json:"diagnosticCount,omitempty"`
	WarningCount    int                 `json:"warningCount,omitempty"`
	Diagnostics     []studio.Diagnostic `json:"diagnostics,omitempty"`
}

type validateOutput struct {
	ProjectID        string              `json:"projectId"`
	Valid            bool                `json:"valid"`
	Errors           int                 `json:"errors"`
	Warnings         int                 `json:"warnings"`
	NextRequiredStep string              `json:"nextRequiredStep"`
	Diagnostics      []studio.Diagnostic `json:"diagnostics"`
}

// New constructs a configured *mcp.Server with Phase 1 resources and semantic tools.
func New(deps Dependencies) *mcp.Server {
	ver := strings.TrimSpace(deps.Version)
	if ver == "" {
		ver = "dev"
	}

	s := mcp.NewServer(&mcp.Implementation{
		Name:    "masih-awam-workspace",
		Version: ver,
	}, nil)

	registerResources(s, deps)
	registerTools(s, deps)
	return s
}

// NewStreamableHTTPHandler returns an http.Handler serving stateless JSON Streamable HTTP MCP requests.
func NewStreamableHTTPHandler(deps Dependencies) http.Handler {
	srv := New(deps)
	return mcp.NewStreamableHTTPHandler(func(_ *http.Request) *mcp.Server {
		return srv
	}, &mcp.StreamableHTTPOptions{
		Stateless:    true,
		JSONResponse: true, // SDK DNS-rebinding protection stays enabled; HTTP boundary enforces Origin/Host policy.
	})
}

// RunStdio runs the MCP server over standard input/output until ctx is cancelled.
func RunStdio(ctx context.Context, deps Dependencies) error {
	return New(deps).Run(ctx, &mcp.StdioTransport{})
}

func registerResources(s *mcp.Server, deps Dependencies) {
	s.AddResource(&mcp.Resource{
		URI:         "workspace://projects",
		Name:        "Workspace Projects",
		Description: "List of all workspace projects with metadata and OCC versions.",
		MIMEType:    "application/json",
	}, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		items, err := deps.Projects.ListProjects(ctx)
		if err != nil {
			return nil, err
		}
		summaries := make([]projectSummary, 0, len(items))
		for _, p := range items {
			if AuthorizeProject(ctx, &p) == nil {
				summaries = append(summaries, summarizeProject(p))
			}
		}
		return jsonResource(req.Params.URI, summaries)
	})

	s.AddResource(&mcp.Resource{
		URI:         "workspace://catalogs/widgets",
		Name:        "Studio Widget Catalog",
		Description: "Canonical shadcn/ui widget catalog supported by Studio screens.",
		MIMEType:    "application/json",
	}, func(_ context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		return jsonResource(req.Params.URI, studio.WidgetCatalog())
	})

	s.AddResource(&mcp.Resource{
		URI:         "workspace://catalogs/patterns",
		Name:        "Studio Layout & Block Templates",
		Description: "Built-in Studio templates (dashboard-page, login-screen, stat-cards, page-header, data-table-card, activity-feed, etc.) usable via ui_mutate_widget_tree(action='insert_pattern').",
		MIMEType:    "application/json",
	}, func(_ context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		return jsonResource(req.Params.URI, studio.PatternCatalog())
	})

	s.AddResource(&mcp.Resource{
		URI:         "workspace://catalogs/flow-nodes",
		Name:        "Studio Flow Node Catalog",
		Description: "Canonical backend and client flow node types.",
		MIMEType:    "application/json",
	}, func(_ context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		return jsonResource(req.Params.URI, studio.FlowNodeCatalog())
	})

	s.AddResource(&mcp.Resource{
		URI:         "workspace://catalogs/stacks",
		Name:        "Studio Stack Catalog",
		Description: "Supported project kinds, stacks, and backend frameworks.",
		MIMEType:    "application/json",
	}, func(_ context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		return jsonResource(req.Params.URI, studio.StackCatalog())
	})

	registerExpressionCatalogResource(s)

	s.AddResourceTemplate(&mcp.ResourceTemplate{
		URITemplate: "workspace://projects/{id}/outline",
		Name:        "Project Outline",
		Description: "Compact folder tree and element index for a workspace project.",
		MIMEType:    "application/json",
	}, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		parts, ok := parseProjectResourceURI(req.Params.URI)
		if !ok || len(parts) != 2 || parts[1] != "outline" {
			return nil, mcp.ResourceNotFoundError(req.Params.URI)
		}
		p, err := loadValidProject(ctx, deps.Projects, parts[0])
		if err != nil {
			return nil, mcp.ResourceNotFoundError(req.Params.URI)
		}
		outline, err := studio.BuildOutline(*p)
		if err != nil {
			return nil, err
		}
		return jsonResource(req.Params.URI, outline)
	})

	s.AddResourceTemplate(&mcp.ResourceTemplate{
		URITemplate: "workspace://projects/{id}/elements/{elementId}",
		Name:        "Project Element",
		Description: "Full canonical JSON definition of a single element inside a project.",
		MIMEType:    "application/json",
	}, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		parts, ok := parseProjectResourceURI(req.Params.URI)
		if !ok || len(parts) != 3 || parts[1] != "elements" {
			return nil, mcp.ResourceNotFoundError(req.Params.URI)
		}
		p, err := loadValidProject(ctx, deps.Projects, parts[0])
		if err != nil {
			return nil, mcp.ResourceNotFoundError(req.Params.URI)
		}
		el, err := studio.GetElement(*p, parts[2])
		if err != nil {
			return nil, mcp.ResourceNotFoundError(req.Params.URI)
		}
		return jsonResource(req.Params.URI, el)
	})

	s.AddResourceTemplate(&mcp.ResourceTemplate{
		URITemplate: "workspace://projects/{id}/diagnostics",
		Name:        "Project Diagnostics",
		Description: "Current domain validation diagnostics for a workspace project.",
		MIMEType:    "application/json",
	}, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		parts, ok := parseProjectResourceURI(req.Params.URI)
		if !ok || len(parts) != 2 || parts[1] != "diagnostics" {
			return nil, mcp.ResourceNotFoundError(req.Params.URI)
		}
		p, err := loadValidProject(ctx, deps.Projects, parts[0])
		if err != nil {
			return nil, mcp.ResourceNotFoundError(req.Params.URI)
		}
		return jsonResource(req.Params.URI, studio.ValidateProject(*p))
	})

	s.AddResourceTemplate(&mcp.ResourceTemplate{
		URITemplate: "workspace://projects/{id}/components",
		Name:        "Project UI Components",
		Description: "Reusable uiComponent catalog (IDs, shadcn slugs, classes, props) defined in the project.",
		MIMEType:    "application/json",
	}, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		parts, ok := parseProjectResourceURI(req.Params.URI)
		if !ok || len(parts) != 2 || parts[1] != "components" {
			return nil, mcp.ResourceNotFoundError(req.Params.URI)
		}
		p, err := loadValidProject(ctx, deps.Projects, parts[0])
		if err != nil {
			return nil, mcp.ResourceNotFoundError(req.Params.URI)
		}
		comps, err := studio.ListComponents(*p)
		if err != nil {
			return nil, err
		}
		return jsonResource(req.Params.URI, comps)
	})

	s.AddResourceTemplate(&mcp.ResourceTemplate{
		URITemplate: "workspace://projects/{id}/blocks",
		Name:        "Project Reusable Blocks",
		Description: "Reusable UI blocks with their input parameters and emitted events.",
		MIMEType:    "application/json",
	}, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		parts, ok := parseProjectResourceURI(req.Params.URI)
		if !ok || len(parts) != 2 || parts[1] != "blocks" {
			return nil, mcp.ResourceNotFoundError(req.Params.URI)
		}
		p, err := loadValidProject(ctx, deps.Projects, parts[0])
		if err != nil {
			return nil, mcp.ResourceNotFoundError(req.Params.URI)
		}
		blocks, err := studio.ListBlocks(*p)
		if err != nil {
			return nil, err
		}
		return jsonResource(req.Params.URI, blocks)
	})

	s.AddResourceTemplate(&mcp.ResourceTemplate{
		URITemplate: "workspace://projects/{id}/contracts",
		Name:        "Project Data & Logic Contracts",
		Description: "Structures (DTOs), exposed/external services, and client/server action signatures.",
		MIMEType:    "application/json",
	}, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		parts, ok := parseProjectResourceURI(req.Params.URI)
		if !ok || len(parts) != 2 || parts[1] != "contracts" {
			return nil, mcp.ResourceNotFoundError(req.Params.URI)
		}
		p, err := loadValidProject(ctx, deps.Projects, parts[0])
		if err != nil {
			return nil, mcp.ResourceNotFoundError(req.Params.URI)
		}
		contracts, err := studio.ListContracts(*p)
		if err != nil {
			return nil, err
		}
		return jsonResource(req.Params.URI, contracts)
	})
}

func registerTools(s *mcp.Server, deps Dependencies) {
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}
	destructiveTrue := true
	destructive := &mcp.ToolAnnotations{DestructiveHint: &destructiveTrue}

	mcp.AddTool(s, &mcp.Tool{
		Name:        "project_list",
		Title:       "List Projects",
		Description: "List all workspace projects with their kind, stack, and OCC version.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, listProjectsOutput, error) {
		items, err := deps.Projects.ListProjects(ctx)
		if err != nil {
			return nil, listProjectsOutput{}, err
		}
		out := listProjectsOutput{Projects: make([]projectSummary, 0, len(items))}
		for _, p := range items {
			if AuthorizeProject(ctx, &p) == nil {
				out.Projects = append(out.Projects, summarizeProject(p))
			}
		}
		return nil, out, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "project_create",
		Title:       "Create Project",
		Description: "Create a new Workspace project (lowcode or highcode) with canonical initial state. Backend/fullstack Low-Code projects default to SQLite unless external database settings are supplied.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in studio.CreateProjectInput) (*mcp.CallToolResult, createProjectOutput, error) {
		p, err := studio.CreateProjectDocument(in)
		if err != nil {
			return nil, createProjectOutput{}, actionableErr(err)
		}
		if err := admitGovernanceMutation(ctx, deps, "", p.ID, p.AuthoringMode, ""); err != nil {
			if err2 := admitGovernanceMutation(ctx, deps, "", p.Name, p.AuthoringMode, ""); err2 != nil {
				return nil, createProjectOutput{}, err
			}
		}
		if scope, ok := AuthScopeFromContext(ctx); ok {
			if scope.Restricted && !slices.Contains(scope.AllowedProjects, p.ID) {
				return nil, createProjectOutput{}, ErrProjectAccessDenied
			}
			if scope.UserID != "" {
				if doc, dErr := studio.ParseDocument(p.Data); dErr == nil {
					doc["ownerId"] = scope.UserID
					if encoded, mErr := json.Marshal(doc); mErr == nil {
						p.Data = string(encoded)
						p.OwnerID = scope.UserID
					}
				}
			}
		}
		if err := deps.Projects.CreateProject(ctx, p); err != nil {
			return nil, createProjectOutput{}, actionableErr(err)
		}
		rebindGovernanceRevision(ctx, deps, p.ID, "", "1")
		if p.AuthoringMode == domain.AuthoringModeHighCode && deps.SourceFiles != nil {
			_, _ = deps.SourceFiles.InitBlank(ctx, p.ID, p.Name, "mcp")
		}
		deps.Events.Publish(studio.ProjectEvent{Type: "project.updated", ProjectID: p.ID, Version: 1, Source: "mcp"})
		next := "Call skills_route(task: <your user request>) FIRST, complete visual resource gathering (web search + web_reference_screenshot on 1-2 real references), confirm scope with the user unless already fully specified, and only then call ui_update_design_tokens or ui_upsert_screen."
		if p.AuthoringMode == domain.AuthoringModeHighCode {
			next = "Use source_list, source_read, source_search, source_apply_changeset, source_history, and source_revert to manage High-Code canonical source files."
		}
		return nil, createProjectOutput{
			Project:          summarizeProject(*p),
			NextRequiredStep: next,
		}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "project_get_outline",
		Title:       "Get Project Outline",
		Description: "Inspect a project's metadata, folders, element counts, and compact element index.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in projectIDInput) (*mcp.CallToolResult, studio.ProjectOutline, error) {
		p, err := loadValidProject(ctx, deps.Projects, in.ProjectID)
		if err != nil {
			return nil, studio.ProjectOutline{}, actionableErr(err)
		}
		outline, err := studio.BuildOutline(*p)
		if err != nil {
			return nil, studio.ProjectOutline{}, actionableErr(err)
		}
		return nil, outline, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "project_get_element",
		Title:       "Get Project Element",
		Description: "Inspect the full JSON definition of a single element inside a project.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in getElementInput) (*mcp.CallToolResult, map[string]any, error) {
		p, err := loadValidProject(ctx, deps.Projects, in.ProjectID)
		if err != nil {
			return nil, nil, actionableErr(err)
		}
		el, err := studio.GetElement(*p, in.ElementID)
		if err != nil {
			return nil, nil, actionableErr(err)
		}
		return nil, el, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "project_update_settings",
		Title:       "Update Project Settings",
		Description: "Update top-level project settings (name, description, colorId, schemas, CSS/motion) with optional OCC expectedVersion.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in updateSettingsInput) (*mcp.CallToolResult, mutationOutput, error) {
		return mutateProject(ctx, deps, in.ProjectID, in.ExpectedVersion, func(doc map[string]any) error {
			return studio.UpdateProjectSettings(doc, studio.UpdateSettingsInput{
				Name:                in.Name,
				Description:         in.Description,
				ColorID:             in.ColorID,
				Schemas:             in.Schemas,
				Database:            in.Database,
				FontStylesheets:     in.FontStylesheets,
				PrototypeCSS:        in.PrototypeCSS,
				MotionScript:        in.MotionScript,
				DependencyOverrides: in.DependencyOverrides,
			})
		})
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "project_manage_folders",
		Title:       "Manage Project Folders",
		Description: "Create, rename, or delete a Studio folder (enforces max 2 levels deep; deleting promotes children).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in manageFoldersInput) (*mcp.CallToolResult, mutationOutput, error) {
		return mutateProject(ctx, deps, in.ProjectID, in.ExpectedVersion, func(doc map[string]any) error {
			_, err := studio.ManageFolder(doc, studio.ManageFolderInput{
				Action:   in.Action,
				FolderID: in.FolderID,
				Scope:    in.Scope,
				ParentID: in.ParentID,
				Name:     in.Name,
			})
			return err
		})
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "project_manage_imports",
		Title:       "Manage Project Imports",
		Description: "Add or remove imported Database tables or Backend exposed services idempotently.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in manageImportsInput) (*mcp.CallToolResult, mutationOutput, error) {
		return mutateProject(ctx, deps, in.ProjectID, in.ExpectedVersion, func(doc map[string]any) error {
			return studio.ManageImport(doc, studio.ManageImportInput{
				Action:    in.Action,
				ProjectID: in.SourceProjectID,
				TargetID:  in.TargetID,
				FolderID:  in.FolderID,
			})
		})
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "project_delete_element",
		Title:       "Delete Project Element",
		Description: "Remove a single element (screen, block, entity, flow, etc.) by ID from a project.",
		Annotations: destructive,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in deleteElementInput) (*mcp.CallToolResult, mutationOutput, error) {
		return mutateProject(ctx, deps, in.ProjectID, in.ExpectedVersion, func(doc map[string]any) error {
			_, err := studio.DeleteElement(doc, in.ElementID)
			return err
		})
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "project_delete",
		Title:       "Delete Project",
		Description: "Permanently delete a workspace project. Requires confirm=true.",
		Annotations: destructive,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in deleteProjectInput) (*mcp.CallToolResult, mutationOutput, error) {
		if !in.Confirm {
			return nil, mutationOutput{}, actionableErr(studio.ErrConfirmationRequired)
		}
		existing, err := loadValidProject(ctx, deps.Projects, in.ProjectID)
		if err != nil {
			return nil, mutationOutput{}, actionableErr(err)
		}
		if err := admitGovernanceMutation(ctx, deps, existing.ID, "", existing.AuthoringMode, ""); err != nil {
			return nil, mutationOutput{}, err
		}
		if err := deps.Projects.DeleteProject(ctx, in.ProjectID); err != nil {
			return nil, mutationOutput{}, actionableErr(err)
		}
		deps.Events.Publish(studio.ProjectEvent{Type: "project.deleted", ProjectID: in.ProjectID, Source: "mcp"})
		return nil, mutationOutput{ProjectID: in.ProjectID, Status: "deleted"}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "project_validate",
		Title:       "Validate Project",
		Description: "Run canonical domain validation on a project and return structured diagnostics. MANDATORY: fix ALL errors AND warnings before finishing. Publishing is manual-only: never call project_verify_publish unless the user explicitly requests publication.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in projectIDInput) (*mcp.CallToolResult, validateOutput, error) {
		p, err := loadValidProject(ctx, deps.Projects, in.ProjectID)
		if err != nil {
			return nil, validateOutput{}, actionableErr(err)
		}
		diags := studio.ValidateProject(*p)
		errCount, warnCount := 0, 0
		for _, d := range diags {
			switch d.Severity {
			case "error":
				errCount++
			case "warning":
				warnCount++
			}
		}
		if diags == nil {
			diags = []studio.Diagnostic{}
		}
		nextStep := "Validation clean (0 errors, 0 warnings). Development handoff may proceed after review. Publishing is manual-only: do NOT call project_verify_publish automatically; run it only when the user explicitly requests publication."
		if errCount > 0 || warnCount > 0 {
			nextStep = "BLOCKED: Fix EVERY validation error AND warning in diagnostics before reporting completion. Re-run project_validate until 0 errors & 0 warnings. Publishing is manual-only: do NOT run project_verify_publish automatically."
		}
		return nil, validateOutput{
			ProjectID:        p.ID,
			Valid:            errCount == 0,
			Errors:           errCount,
			Warnings:         warnCount,
			NextRequiredStep: nextStep,
			Diagnostics:      diags,
		}, nil
	})

	registerUITools(s, deps)
	registerDataLogicTools(s, deps)
	registerAssetTools(s, deps)
	registerAssetFileTool(s, deps)
	registerPublishTools(s, deps)
	registerDependencyTools(s, deps)
	registerTestTools(s, deps)
	registerScreenshotTool(s, deps)
	registerGovernanceTools(s, deps)
	registerSkillsTools(s, deps)
	registerSourceTools(s, deps)
	registerGitHubTools(s, deps)
	registerHandoffTools(s, deps)
	registerExecTools(s, deps)
	registerPreviewTools(s, deps)
	registerSourceVerifyTools(s, deps)
}

func mutateProject(ctx context.Context, deps Dependencies, projectID string, expected *int64, fn func(doc map[string]any) error) (*mcp.CallToolResult, mutationOutput, error) {
	if !domain.ValidProjectID(projectID) {
		return nil, mutationOutput{}, actionableErr(domain.ErrInvalidProject)
	}
	var updatedID string
	var prevVer int64
	var nextVer int64
	var mode string
	var draftDiags []studio.Diagnostic
	var warnCount int

	applyAndValidate := func(current domain.Project) (map[string]any, *domain.Project, error) {
		doc, err := studio.ParseDocument(current.Data)
		if err != nil {
			return nil, nil, err
		}
		curVer := studio.VersionOf(doc)
		prevVer = curVer
		mode = domain.NormalizeAuthoringMode(current.AuthoringMode)
		if err := admitGovernanceMutation(ctx, deps, current.ID, "", mode, fmt.Sprintf("%d", curVer)); err != nil {
			return nil, nil, err
		}
		if err := fn(doc); err != nil {
			return nil, nil, err
		}
		encoded, err := studio.EncodeProject(doc, current)
		if err != nil {
			return nil, nil, err
		}
		hard, draft, warns := studio.PartitionSaveDiagnostics(studio.ValidateProject(*encoded))
		if len(hard) > 0 {
			return nil, nil, studio.FormatHardValidationError(hard)
		}
		draftDiags, warnCount = draft, warns
		return doc, encoded, nil
	}

	if atomicStore, ok := deps.Projects.(atomicProjectStore); ok {
		updated, ver, err := atomicStore.MutateProject(ctx, projectID, expected, func(current domain.Project) (domain.Project, error) {
			if err := AuthorizeProject(ctx, &current); err != nil {
				return domain.Project{}, err
			}
			_, encoded, err := applyAndValidate(current)
			if err != nil {
				return domain.Project{}, err
			}
			return *encoded, nil
		})
		if err != nil {
			return nil, mutationOutput{}, actionableErr(err)
		}
		updatedID, nextVer = updated.ID, ver
	} else {
		p, err := deps.Projects.ProjectByID(ctx, projectID)
		if err != nil {
			return nil, mutationOutput{}, actionableErr(err)
		}
		if err := AuthorizeProject(ctx, p); err != nil {
			return nil, mutationOutput{}, actionableErr(err)
		}
		doc, _, err := applyAndValidate(*p)
		if err != nil {
			return nil, mutationOutput{}, actionableErr(err)
		}
		if nextVer, err = studio.BumpVersion(doc, expected); err != nil {
			return nil, mutationOutput{}, actionableErr(err)
		}
		updated, err := studio.EncodeProject(doc, *p)
		if err != nil {
			return nil, mutationOutput{}, actionableErr(err)
		}
		if err := deps.Projects.SaveProject(ctx, updated); err != nil {
			return nil, mutationOutput{}, actionableErr(err)
		}
		updatedID = updated.ID
	}

	deps.Events.Publish(studio.ProjectEvent{Type: "project.updated", ProjectID: updatedID, Version: nextVer, Source: "mcp"})
	rebindGovernanceRevision(ctx, deps, updatedID, fmt.Sprintf("%d", prevVer), fmt.Sprintf("%d", nextVer))
	diagCount := len(draftDiags)
	if len(draftDiags) > 25 {
		draftDiags = draftDiags[:25]
	}
	return nil, mutationOutput{ProjectID: updatedID, Version: nextVer, Status: "updated", PublishGate: publishGateReminder, DiagnosticCount: diagCount, WarningCount: warnCount, Diagnostics: draftDiags}, nil
}

func loadValidProject(ctx context.Context, store ProjectStore, id string) (*domain.Project, error) {
	if !domain.ValidProjectID(id) {
		return nil, domain.ErrInvalidProject
	}
	p, err := store.ProjectByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := AuthorizeProject(ctx, p); err != nil {
		return nil, err
	}
	return p, nil
}

func summarizeProject(p domain.Project) projectSummary {
	doc, _ := studio.ParseDocument(p.Data)
	return projectSummary{
		ID:        p.ID,
		Name:      p.Name,
		Kind:      p.Kind,
		StackID:   p.StackID,
		Version:   studio.VersionOf(doc),
		UpdatedAt: p.UpdatedAt.UTC().Format("2006-01-02T15:04:05.000Z"),
	}
}

func parseProjectResourceURI(uri string) ([]string, bool) {
	rest, ok := strings.CutPrefix(uri, "workspace://projects/")
	if !ok || rest == "" {
		return nil, false
	}
	return strings.Split(rest, "/"), true
}
