package mcpserver

import (
	"context"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/webui"
)

type skillsRouteInput struct {
	Task          string   `json:"task" jsonschema:"Short description of the user's request or feature being built"`
	Topics        []string `json:"topics,omitempty" jsonschema:"Optional explicit skill topics"`
	ProjectID     string   `json:"projectId,omitempty" jsonschema:"Optional project ID for mode-aware skill routing (lowcode vs highcode)"`
	AuthoringMode string   `json:"authoringMode,omitempty" jsonschema:"Optional explicit authoring mode override (lowcode or highcode)"`
}

type skillsRouteOutput struct {
	AuthoringMode string   `json:"authoringMode"`
	RoutedSkills  []string `json:"routedSkills"`
	Count         int      `json:"count"`
	Instructions  string   `json:"instructions"`
}

type skillsListInput struct {
	AuthoringMode string `json:"authoringMode,omitempty" jsonschema:"Filter skills by mode: all, lowcode, or highcode"`
}

type skillMetadata struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Mode        string `json:"mode"` // "lowcode" | "highcode"
}

type skillsListOutput struct {
	Skills []skillMetadata `json:"skills"`
}

type skillsGetInput struct {
	Name string `json:"name" jsonschema:"Skill directory name (e.g. highcode-core)"`
}

type skillsGetOutput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Mode        string `json:"mode"`
	Content     string `json:"content"`
}

var coreRoutedSkills = []string{
	"competitive-research-teardown",
	"product-scoping-requirements",
	"data-logic-architecture",
	"design-system-tokens",
	"anti-ai-slop",
	"ui-layout-composition",
	"frontend-design-craft",
	"ux-copywriting-microcopy",
	"ux-usability-flow-architecture",
	"visual-qa-self-review",
}

var allCompanionSkills = []string{
	"accessibility-responsive-audit",
	"anti-ai-slop",
	"art-direction-image-prompting",
	"competitive-research-teardown",
	"data-logic-architecture",
	"data-visualization-dashboards",
	"design-system-tokens",
	"frontend-design-craft",
	"gsap-motion",
	"product-scoping-requirements",
	"remotion-programmatic-video",
	"svg-design-mastery",
	"threejs-3d-scenes",
	"ui-layout-composition",
	"ux-copywriting-microcopy",
	"ux-usability-flow-architecture",
	"visual-qa-self-review",
}

var highCodeSkills = []string{
	"highcode-core",
	"highcode-checkout-handoff",
	"highcode-languages",
	"highcode-media-neutral",
	"highcode-verify-before-publish",
}

var topicSkillMap = map[string][]string{
	"landing":       {"svg-design-mastery", "art-direction-image-prompting", "gsap-motion", "accessibility-responsive-audit"},
	"svg":           {"svg-design-mastery"},
	"motion":        {"gsap-motion"},
	"3d":            {"threejs-3d-scenes"},
	"video":         {"remotion-programmatic-video"},
	"dashboard":     {"data-visualization-dashboards", "data-logic-architecture", "product-scoping-requirements", "ux-usability-flow-architecture"},
	"flow":          {"ux-usability-flow-architecture"},
	"data-logic":    {"data-logic-architecture", "product-scoping-requirements"},
	"images":        {"art-direction-image-prompting"},
	"a11y":          {"accessibility-responsive-audit"},
	"scoping":       {"product-scoping-requirements"},
	"design-tokens": {"design-system-tokens"},
	"layout":        {"ui-layout-composition"},
	"copy":          {"ux-copywriting-microcopy"},
	"research":      {"competitive-research-teardown"},
	"qa":            {"visual-qa-self-review"},
}

type keywordRouteRule struct {
	keywords []string
	skills   []string
}

var keywordRouteRules = []keywordRouteRule{
	{
		keywords: []string{"landing", "hero", "clone", "marketing", "homepage", "home", "website", "1:1"},
		skills:   []string{"svg-design-mastery", "art-direction-image-prompting", "gsap-motion", "accessibility-responsive-audit"},
	},
	{
		keywords: []string{"svg", "vector", "icon", "illustration", "diagram", "logo", "brand"},
		skills:   []string{"svg-design-mastery"},
	},
	{
		keywords: []string{"motion", "animation", "animasi", "gsap", "scroll", "parallax", "hover"},
		skills:   []string{"gsap-motion"},
	},
	{
		keywords: []string{"3d", "three", "threejs", "webgl", "glb", "gltf", "spatial"},
		skills:   []string{"threejs-3d-scenes"},
	},
	{
		keywords: []string{"video", "remotion", "reel", "demo"},
		skills:   []string{"remotion-programmatic-video"},
	},
	{
		keywords: []string{"dashboard", "admin", "erp", "iot", "analytics", "chart", "table", "opname", "inventory", "kpi"},
		skills:   []string{"data-visualization-dashboards", "data-logic-architecture", "product-scoping-requirements"},
	},
	{
		keywords: []string{"data", "api", "backend", "fullstack", "database", "logic", "auth", "crud", "sql"},
		skills:   []string{"data-logic-architecture", "product-scoping-requirements"},
	},
	{
		keywords: []string{"image", "photo", "artwork", "mockup", "gambar"},
		skills:   []string{"art-direction-image-prompting"},
	},
	{
		keywords: []string{"a11y", "accessibility", "responsive", "mobile"},
		skills:   []string{"accessibility-responsive-audit"},
	},
}

func routeSkillNames(task string, topics []string) []string {
	selected := make(map[string]bool, len(allCompanionSkills))
	for _, s := range coreRoutedSkills {
		selected[s] = true
	}

	for _, rawTopic := range topics {
		t := strings.ToLower(strings.TrimSpace(rawTopic))
		if t == "all" {
			out := slices.Clone(allCompanionSkills)
			slices.Sort(out)
			return out
		}
		for _, s := range topicSkillMap[t] {
			selected[s] = true
		}
	}

	lowerTask := strings.ToLower(task)
	for _, rule := range keywordRouteRules {
		for _, kw := range rule.keywords {
			if strings.Contains(lowerTask, kw) {
				for _, s := range rule.skills {
					selected[s] = true
				}
				break
			}
		}
	}

	out := make([]string, 0, len(selected))
	for s := range selected {
		out = append(out, s)
	}
	slices.Sort(out)
	return out
}

func tokenizeKeywords(text string) map[string]bool {
	words := make(map[string]bool)
	for _, w := range strings.FieldsFunc(text, func(r rune) bool {
		return !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'))
	}) {
		words[w] = true
	}
	return words
}

func hasAnyKeyword(words map[string]bool, keywords ...string) bool {
	for _, kw := range keywords {
		if words[kw] {
			return true
		}
	}
	return false
}

func routeSkillNamesForMode(mode, task string, topics []string) []string {
	if domain.NormalizeAuthoringMode(mode) != domain.AuthoringModeHighCode {
		return routeSkillNames(task, topics)
	}

	selected := map[string]bool{
		"highcode-core":                  true,
		"highcode-checkout-handoff":      true,
		"highcode-verify-before-publish": true,
		"product-scoping-requirements":   true,
	}
	for _, t := range topics {
		if strings.EqualFold(strings.TrimSpace(t), "all") {
			for _, s := range highCodeSkills {
				selected[s] = true
			}
			for _, s := range allCompanionSkills {
				selected[s] = true
			}
		}
	}

	lower := strings.ToLower(task)
	for _, t := range topics {
		lower += " " + strings.ToLower(strings.TrimSpace(t))
	}
	words := tokenizeKeywords(lower)

	if hasAnyKeyword(words, "go", "golang", "rust", "cargo", "node", "nodejs", "typescript", "ts", "js", "cli", "library", "worker", "api", "backend", "server", "db", "sql", "database") {
		selected["highcode-languages"] = true
		selected["data-logic-architecture"] = true
	}
	if hasAnyKeyword(words, "video", "media", "ffmpeg", "render", "frame", "audio", "mp4", "webm") {
		selected["highcode-media-neutral"] = true
	}
	if words["remotion"] {
		selected["remotion-programmatic-video"] = true
	}
	if hasAnyKeyword(words, "ui", "frontend", "react", "nextjs", "web", "landing", "hero", "clone", "website", "dashboard", "admin", "erp", "app", "shadcn", "tailwind", "css", "design", "page", "screen", "component") {
		for _, s := range []string{
			"competitive-research-teardown",
			"anti-ai-slop",
			"design-system-tokens",
			"ui-layout-composition",
			"frontend-design-craft",
			"ux-copywriting-microcopy",
			"ux-usability-flow-architecture",
			"accessibility-responsive-audit",
			"visual-qa-self-review",
		} {
			selected[s] = true
		}
	}
	if hasAnyKeyword(words, "landing", "hero", "clone", "website", "image", "photo", "art") {
		selected["art-direction-image-prompting"] = true
		selected["svg-design-mastery"] = true
		selected["gsap-motion"] = true
	}
	if hasAnyKeyword(words, "dashboard", "admin", "erp", "iot", "chart", "analytics", "table", "tables", "kpi") {
		selected["data-visualization-dashboards"] = true
		selected["data-logic-architecture"] = true
	}
	if hasAnyKeyword(words, "motion", "gsap", "animate", "animation", "scroll", "parallax") {
		selected["gsap-motion"] = true
	}
	if hasAnyKeyword(words, "3d", "three", "threejs", "webgl", "webgpu", "canvas", "glb") {
		selected["threejs-3d-scenes"] = true
	}
	if hasAnyKeyword(words, "svg", "vector", "icon", "diagram", "logo") {
		selected["svg-design-mastery"] = true
	}

	out := make([]string, 0, len(selected))
	for s := range selected {
		out = append(out, s)
	}
	slices.Sort(out)
	return out
}

func parseSkillFrontmatter(raw []byte, fallbackName string) (name, description string) {
	text := string(raw)
	name = fallbackName
	if !strings.HasPrefix(text, "---\n") {
		return name, ""
	}
	rest := strings.TrimPrefix(text, "---\n")
	end := strings.Index(rest, "\n---\n")
	if end < 0 {
		return name, ""
	}
	for _, line := range strings.Split(rest[:end], "\n") {
		if k, v, ok := strings.Cut(line, ":"); ok {
			key := strings.TrimSpace(k)
			val := strings.Trim(strings.TrimSpace(v), `"'`)
			switch key {
			case "name":
				if val != "" {
					name = val
				}
			case "description":
				description = val
			}
		}
	}
	return name, description
}

func allCatalogSkills(modeFilter string) []skillMetadata {
	skillsFS, err := webui.SkillsFS()
	if err != nil {
		return nil
	}
	filter := strings.ToLower(strings.TrimSpace(modeFilter))
	var out []skillMetadata
	addGroup := func(names []string, mode string) {
		if filter != "" && filter != "all" && filter != mode {
			return
		}
		for _, n := range names {
			data, rErr := fs.ReadFile(skillsFS, n+"/SKILL.md")
			if rErr != nil {
				continue
			}
			_, desc := parseSkillFrontmatter(data, n)
			out = append(out, skillMetadata{Name: n, Description: desc, Mode: mode})
		}
	}
	addGroup(highCodeSkills, "highcode")
	addGroup(allCompanionSkills, "lowcode")
	return out
}

func isKnownSkill(name string) (string, bool) {
	if slices.Contains(highCodeSkills, name) {
		return "highcode", true
	}
	if slices.Contains(allCompanionSkills, name) {
		return "lowcode", true
	}
	return "", false
}

func registerSkillsTools(s *mcp.Server, deps Dependencies) {
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}

	s.AddResource(&mcp.Resource{
		URI:         "workspace://skills",
		Name:        "Agent Skills Catalog",
		Description: "Progressive-disclosure catalog of built-in Low-Code and High-Code Agent Skills.",
		MIMEType:    "application/json",
	}, func(_ context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		return jsonResource(req.Params.URI, map[string]any{"skills": allCatalogSkills("all")})
	})

	s.AddResourceTemplate(&mcp.ResourceTemplate{
		URITemplate: "workspace://skills/{name}",
		Name:        "Agent Skill Definition",
		Description: "Full SKILL.md instructions for a single built-in Agent Skill.",
		MIMEType:    "text/markdown",
	}, func(_ context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		name, ok := strings.CutPrefix(req.Params.URI, "workspace://skills/")
		if !ok || name == "" || strings.Contains(name, "/") || strings.Contains(name, "..") {
			return nil, mcp.ResourceNotFoundError(req.Params.URI)
		}
		if _, known := isKnownSkill(name); !known {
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
		Description: "List built-in Low-Code and High-Code Agent Skills metadata (name, description, mode) for progressive disclosure.",
		Annotations: readOnly,
	}, func(_ context.Context, _ *mcp.CallToolRequest, in skillsListInput) (*mcp.CallToolResult, skillsListOutput, error) {
		items := allCatalogSkills(in.AuthoringMode)
		if items == nil {
			items = []skillMetadata{}
		}
		return nil, skillsListOutput{Skills: items}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "skills_get",
		Title:       "Get Agent Skill",
		Description: "Load the full SKILL.md instructions for a single built-in Agent Skill by name.",
		Annotations: readOnly,
	}, func(_ context.Context, _ *mcp.CallToolRequest, in skillsGetInput) (*mcp.CallToolResult, skillsGetOutput, error) {
		name := strings.TrimSpace(in.Name)
		mode, known := isKnownSkill(name)
		if !known {
			return nil, skillsGetOutput{}, fmt.Errorf("unknown skill %q", name)
		}
		skillsFS, err := webui.SkillsFS()
		if err != nil {
			return nil, skillsGetOutput{}, fmt.Errorf("skills filesystem unavailable: %w", err)
		}
		data, err := fs.ReadFile(skillsFS, name+"/SKILL.md")
		if err != nil {
			return nil, skillsGetOutput{}, fmt.Errorf("read skill %q: %w", name, err)
		}
		parsedName, desc := parseSkillFrontmatter(data, name)
		return nil, skillsGetOutput{
			Name:        parsedName,
			Description: desc,
			Mode:        mode,
			Content:     string(data),
		}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "skills_route",
		Title:       "Route & Load Required Skills",
		Description: "Mode-aware skill router: routes Low-Code UI/model tasks to visual Studio skills and High-Code tasks (or projectId) to High-Code checkout, language, and engine-neutral skills.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in skillsRouteInput) (*mcp.CallToolResult, skillsRouteOutput, error) {
		mode := domain.NormalizeAuthoringMode(strings.TrimSpace(in.AuthoringMode))
		if pid := strings.TrimSpace(in.ProjectID); pid != "" && deps.Projects != nil {
			p, err := loadValidProject(ctx, deps.Projects, pid)
			if err != nil {
				return nil, skillsRouteOutput{}, actionableErr(err)
			}
			mode = domain.NormalizeAuthoringMode(p.AuthoringMode)
		}
		skillsFS, err := webui.SkillsFS()
		if err != nil {
			return nil, skillsRouteOutput{}, fmt.Errorf("skills filesystem unavailable: %w", err)
		}
		routed := routeSkillNamesForMode(mode, in.Task, in.Topics)
		var b strings.Builder
		for i, name := range routed {
			data, readErr := fs.ReadFile(skillsFS, name+"/SKILL.md")
			if readErr != nil {
				return nil, skillsRouteOutput{}, fmt.Errorf("read routed skill %q: %w", name, readErr)
			}
			if i > 0 {
				b.WriteString("\n\n---\n\n")
			}
			b.WriteString("# SKILL: ")
			b.WriteString(name)
			b.WriteString("\n\n")
			b.Write(data)
		}
		return nil, skillsRouteOutput{
			AuthoringMode: mode,
			RoutedSkills:  routed,
			Count:         len(routed),
			Instructions:  b.String(),
		}, nil
	})
}
