package mcpserver

import (
	"context"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/webui"
)

type skillsRouteInput struct {
	Task   string   `json:"task" jsonschema:"Short description of the user's request or feature being built (e.g. 'clone linear.app homepage' or 'IoT telemetry dashboard in Fluent style')"`
	Topics []string `json:"topics,omitempty" jsonschema:"Optional explicit skill topics: landing, dashboard, svg, motion, 3d, video, design-tokens, layout, copy, data-logic, a11y, qa, research, scoping, images, all"`
}

type skillsRouteOutput struct {
	RoutedSkills []string `json:"routedSkills"`
	Count        int      `json:"count"`
	Instructions string   `json:"instructions"`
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

func registerSkillsTools(s *mcp.Server) {
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}

	mcp.AddTool(s, &mcp.Tool{
		Name:        "skills_route",
		Title:       "Route & Load Required Skills",
		Description: "MANDATORY FIRST STEP before ui_update_design_tokens or ui_upsert_screen: routes your task to all required Workspace design, SVG, motion, 3D, dashboard, and QA skills and returns their full instructions in one call.",
		Annotations: readOnly,
	}, func(_ context.Context, _ *mcp.CallToolRequest, in skillsRouteInput) (*mcp.CallToolResult, skillsRouteOutput, error) {
		skillsFS, err := webui.SkillsFS()
		if err != nil {
			return nil, skillsRouteOutput{}, fmt.Errorf("skills filesystem unavailable: %w", err)
		}
		routed := routeSkillNames(in.Task, in.Topics)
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
			RoutedSkills: routed,
			Count:        len(routed),
			Instructions: b.String(),
		}, nil
	})
}
