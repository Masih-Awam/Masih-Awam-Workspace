package mcpserver

import (
	"context"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/skills"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/webui"
)

type skillsRouteInput struct {
	Task          string   `json:"task" jsonschema:"Short description of the user's request or feature being built"`
	Topics        []string `json:"topics,omitempty" jsonschema:"Optional explicit skill topics"`
	ProjectID     string   `json:"projectId,omitempty" jsonschema:"Optional project ID for mode-aware skill routing (lowcode vs highcode)"`
	AuthoringMode string   `json:"authoringMode,omitempty" jsonschema:"Optional explicit authoring mode override (lowcode or highcode)"`
}

type skillsListInput struct {
	AuthoringMode string `json:"authoringMode,omitempty" jsonschema:"Filter skills by mode: all, universal, shared, lowcode, or highcode"`
}

type skillMetadata struct {
	Name                    string   `json:"name"`
	Description             string   `json:"description"`
	Mode                    string   `json:"mode"`
	Version                 string   `json:"version,omitempty"`
	EstimatedMetadataTokens int      `json:"estimatedMetadataTokens"`
	References              []string `json:"references,omitempty"`
}

type skillsListOutput struct {
	ManifestVersion string          `json:"manifestVersion"`
	PolicyVersion   string          `json:"policyVersion"`
	BundleDigest    string          `json:"bundleDigest"`
	Skills          []skillMetadata `json:"skills"`
}

type skillsGetInput struct {
	Name      string `json:"name" jsonschema:"Skill directory name (e.g. highcode-core, masih-awam-workspace)"`
	Reference string `json:"reference,omitempty" jsonschema:"Optional relative reference path inside the skill (e.g. references/project-workflow.md)"`
}

type skillsGetOutput struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Mode        string   `json:"mode"`
	Version     string   `json:"version,omitempty"`
	Reference   string   `json:"reference,omitempty"`
	References  []string `json:"references,omitempty"`
	Content     string   `json:"content"`
}

func registerSkillsTools(s *mcp.Server, deps Dependencies) {
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}

	s.AddResource(&mcp.Resource{
		URI:         "workspace://skills",
		Name:        "Agent Skills Catalog",
		Description: "Canonical progressive-disclosure catalog of universal, shared, Low-Code, and High-Code Agent Skills.",
		MIMEType:    "application/json",
	}, func(_ context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		cat, _, err := skills.LoadDefaultCatalog()
		if err != nil {
			return nil, err
		}
		return jsonResource(req.Params.URI, cat)
	})

	s.AddResourceTemplate(&mcp.ResourceTemplate{
		URITemplate: "workspace://skills/{name}",
		Name:        "Agent Skill Definition",
		Description: "Full SKILL.md instructions for a single canonical Agent Skill.",
		MIMEType:    "text/markdown",
	}, func(_ context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		name, ok := strings.CutPrefix(req.Params.URI, "workspace://skills/")
		if !ok || name == "" || strings.Contains(name, "/") || strings.Contains(name, "..") {
			return nil, mcp.ResourceNotFoundError(req.Params.URI)
		}
		cat, _, err := skills.LoadDefaultCatalog()
		if err != nil {
			return nil, err
		}
		if _, found := findCatalogEntry(cat, name); !found {
			return nil, mcp.ResourceNotFoundError(req.Params.URI)
		}
		skillsFS, err := webui.SkillsFS()
		if err != nil {
			return nil, err
		}
		data, err := fs.ReadFile(skillsFS, name+"/SKILL.md")
		if err != nil {
			return nil, mcp.ResourceNotFoundError(req.Params.URI)
		}
		return &mcp.ReadResourceResult{
			Contents: []*mcp.ResourceContents{{
				URI:      req.Params.URI,
				MIMEType: "text/markdown",
				Text:     string(data),
			}},
		}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "skills_list",
		Title:       "List Agent Skills",
		Description: "List canonical Agent Skills metadata (name, description, mode, version, references) for progressive disclosure.",
		Annotations: readOnly,
	}, func(_ context.Context, _ *mcp.CallToolRequest, in skillsListInput) (*mcp.CallToolResult, skillsListOutput, error) {
		filter := strings.ToLower(strings.TrimSpace(in.AuthoringMode))
		if filter != "" && filter != "all" && filter != skills.ModeUniversal && filter != skills.ModeShared && filter != skills.ModeLowCode && filter != skills.ModeHighCode {
			return nil, skillsListOutput{}, fmt.Errorf("invalid authoringMode filter %q: must be all, universal, shared, lowcode, or highcode", in.AuthoringMode)
		}
		cat, _, err := skills.LoadDefaultCatalog()
		if err != nil {
			return nil, skillsListOutput{}, err
		}
		items := make([]skillMetadata, 0, len(cat.Skills))
		for _, entry := range cat.Skills {
			if filter != "" && filter != "all" && entry.Mode != filter {
				if !(filter == skills.ModeLowCode && (entry.Mode == skills.ModeUniversal || entry.Mode == skills.ModeShared)) &&
					!(filter == skills.ModeHighCode && (entry.Mode == skills.ModeUniversal || entry.Mode == skills.ModeShared)) {
					continue
				}
			}
			items = append(items, skillMetadata{
				Name:                    entry.Name,
				Description:             entry.Description,
				Mode:                    entry.Mode,
				Version:                 entry.Version,
				EstimatedMetadataTokens: entry.EstimatedMetadataTokens,
				References:              entry.References,
			})
		}
		return nil, skillsListOutput{
			ManifestVersion: cat.ManifestVersion,
			PolicyVersion:   cat.PolicyVersion,
			BundleDigest:    cat.BundleDigest,
			Skills:          items,
		}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "skills_get",
		Title:       "Get Agent Skill or Reference",
		Description: "Lazily load the full SKILL.md (or a focused relative reference file) for a single canonical Agent Skill by name.",
		Annotations: readOnly,
	}, func(_ context.Context, _ *mcp.CallToolRequest, in skillsGetInput) (*mcp.CallToolResult, skillsGetOutput, error) {
		name := strings.TrimSpace(in.Name)
		cat, _, err := skills.LoadDefaultCatalog()
		if err != nil {
			return nil, skillsGetOutput{}, err
		}
		entry, found := findCatalogEntry(cat, name)
		if !found {
			return nil, skillsGetOutput{}, fmt.Errorf("unknown skill %q", name)
		}
		skillsFS, err := webui.SkillsFS()
		if err != nil {
			return nil, skillsGetOutput{}, fmt.Errorf("skills filesystem unavailable: %w", err)
		}

		relTarget := name + "/SKILL.md"
		ref := strings.TrimSpace(in.Reference)
		if ref != "" {
			cleanRef := path.Clean(strings.TrimPrefix(ref, "/"))
			if strings.Contains(ref, "\\") || strings.HasPrefix(cleanRef, "..") || !fs.ValidPath(cleanRef) {
				return nil, skillsGetOutput{}, fmt.Errorf("invalid reference path %q", ref)
			}
			relTarget = path.Join(name, cleanRef)
		}

		data, err := fs.ReadFile(skillsFS, relTarget)
		if err != nil {
			return nil, skillsGetOutput{}, fmt.Errorf("read skill file %q: %w", relTarget, err)
		}
		return nil, skillsGetOutput{
			Name:        entry.Name,
			Description: entry.Description,
			Mode:        entry.Mode,
			Version:     entry.Version,
			Reference:   ref,
			References:  entry.References,
			Content:     string(data),
		}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "skills_route",
		Title:       "Route & Discover Relevant Skills (Lazy Metadata)",
		Description: "Metadata-only lazy skill router: returns the always-on engineering constitution and recommended contextual skill metadata (call skills_get on demand to load full instructions).",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in skillsRouteInput) (*mcp.CallToolResult, skills.RouteResult, error) {
		projMode := ""
		if pid := strings.TrimSpace(in.ProjectID); pid != "" && deps.Projects != nil {
			p, err := loadValidProject(ctx, deps.Projects, pid)
			if err != nil {
				return nil, skills.RouteResult{}, actionableErr(err)
			}
			projMode = domain.NormalizeAuthoringMode(p.AuthoringMode)
		}
		cat, _, err := skills.LoadDefaultCatalog()
		if err != nil {
			return nil, skills.RouteResult{}, err
		}
		res, err := skills.Route(cat, skills.RouteInput{
			Task:          in.Task,
			Topics:        in.Topics,
			AuthoringMode: in.AuthoringMode,
			ProjectMode:   projMode,
		})
		if err != nil {
			return nil, skills.RouteResult{}, err
		}
		return nil, res, nil
	})
}

func findCatalogEntry(cat skills.Catalog, name string) (skills.Entry, bool) {
	for _, entry := range cat.Skills {
		if entry.Name == name {
			return entry, true
		}
	}
	return skills.Entry{}, false
}
