package skills

import (
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/governance"
)

// RouteInput configures metadata-only lazy skill discovery.
type RouteInput struct {
	Task          string
	Topics        []string
	AuthoringMode string // optional explicit override: lowcode | highcode
	ProjectMode   string // optional project's authoritative mode for conflict detection
}

// RecommendedSkill is metadata-only (no full SKILL.md body).
type RecommendedSkill struct {
	Name            string   `json:"name"`
	Description     string   `json:"description"`
	Mode            string   `json:"mode"`
	Version         string   `json:"version"`
	Reason          string   `json:"reason"`
	EstimatedTokens int      `json:"estimatedTokens"`
	References      []string `json:"references,omitempty"`
}

// RouteBudget reports progressive-disclosure token savings.
type RouteBudget struct {
	MetadataTokens      int `json:"metadataTokens"`
	FullTextTokensSaved int `json:"fullTextTokensSaved"`
}

// RouteResult is the metadata-only output returned by skills_route.
type RouteResult struct {
	PolicyVersion      string             `json:"policyVersion"`
	Constitution       string             `json:"constitution"`
	AuthoringMode      string             `json:"authoringMode"`
	DiscoveryAll       bool               `json:"discoveryAll,omitempty"`
	RecommendedSkills  []RecommendedSkill `json:"recommendedSkills"`
	RoutedSkills       []string           `json:"routedSkills"`
	Count              int                `json:"count"`
	Budget             RouteBudget        `json:"budget"`
	NextActivationHint string             `json:"nextActivationHint"`
}

var topicSkillMap = map[string][]string{
	"workspace":     {"masih-awam-workspace"},
	"landing":       {"competitive-research-teardown", "design-system-tokens", "ui-layout-composition", "frontend-design-craft", "anti-ai-slop", "svg-design-mastery", "art-direction-image-prompting", "gsap-motion", "accessibility-responsive-audit", "visual-qa-self-review"},
	"ui":            {"design-system-tokens", "anti-ai-slop", "ui-layout-composition", "frontend-design-craft", "ux-copywriting-microcopy", "accessibility-responsive-audit", "visual-qa-self-review"},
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
	"highcode":      {"highcode-core", "highcode-checkout-handoff", "highcode-languages", "highcode-verify-before-publish"},
	"media":         {"highcode-media-neutral"},
}

type wordRule struct {
	words  []string
	skills []string
	reason string
}

var contextualWordRules = []wordRule{
	{
		words:  []string{"landing", "hero", "clone", "marketing", "homepage", "home", "website", "halaman", "beranda"},
		skills: []string{"competitive-research-teardown", "design-system-tokens", "anti-ai-slop", "ui-layout-composition", "frontend-design-craft", "ux-copywriting-microcopy", "svg-design-mastery", "art-direction-image-prompting", "gsap-motion", "accessibility-responsive-audit", "visual-qa-self-review"},
		reason: "matched landing/website visual craft intent",
	},
	{
		words:  []string{"ui", "frontend", "react", "nextjs", "page", "screen", "component", "shadcn", "tailwind", "css", "design", "tampilan", "antarmuka", "tombol", "form", "halaman"},
		skills: []string{"design-system-tokens", "anti-ai-slop", "ui-layout-composition", "frontend-design-craft", "ux-copywriting-microcopy", "accessibility-responsive-audit", "visual-qa-self-review"},
		reason: "matched UI/frontend design intent",
	},
	{
		words:  []string{"dashboard", "admin", "erp", "iot", "analytics", "chart", "table", "tables", "opname", "inventory", "kpi", "laporan", "grafik", "dasbor"},
		skills: []string{"data-visualization-dashboards", "data-logic-architecture", "product-scoping-requirements", "ux-usability-flow-architecture"},
		reason: "matched dashboard/ERP analytics intent",
	},
	{
		words:  []string{"svg", "vector", "icon", "diagram", "logo", "ikon", "vektor"},
		skills: []string{"svg-design-mastery"},
		reason: "matched vector/SVG intent",
	},
	{
		words:  []string{"motion", "animation", "animasi", "gsap", "scroll", "parallax"},
		skills: []string{"gsap-motion"},
		reason: "matched motion/GSAP intent",
	},
	{
		words:  []string{"3d", "three", "threejs", "webgl", "webgpu", "glb", "gltf", "spatial"},
		skills: []string{"threejs-3d-scenes"},
		reason: "matched 3D/WebGL intent",
	},
	{
		words:  []string{"remotion"},
		skills: []string{"remotion-programmatic-video"},
		reason: "matched Remotion video intent",
	},
	{
		words:  []string{"image", "photo", "artwork", "mockup", "gambar", "foto", "ilustrasi"},
		skills: []string{"art-direction-image-prompting"},
		reason: "matched art direction/imagery intent",
	},
	{
		words:  []string{"a11y", "accessibility", "wcag", "responsive", "mobile", "aksesibilitas", "responsif"},
		skills: []string{"accessibility-responsive-audit"},
		reason: "matched accessibility/responsive intent",
	},
	{
		words:  []string{"api", "backend", "server", "database", "db", "sql", "crud", "auth", "entity", "basisdata", "otentikasi"},
		skills: []string{"data-logic-architecture", "product-scoping-requirements"},
		reason: "matched backend/data architecture intent",
	},
}

var trivialIntentWords = map[string]bool{
	"typo": true, "typos": true, "spelling": true, "ejaan": true, "ketik": true,
	"whitespace": true, "comment": true, "komentar": true, "rename": true,
}

// Route performs metadata-only lazy skill discovery against cat.
func Route(cat Catalog, in RouteInput) (RouteResult, error) {
	byName := make(map[string]Entry, len(cat.Skills))
	for _, s := range cat.Skills {
		byName[s.Name] = s
	}
	if _, ok := byName["engineering-constitution"]; !ok {
		return RouteResult{}, fmt.Errorf("required universal skill %q is missing from catalog", "engineering-constitution")
	}

	mode := strings.ToLower(strings.TrimSpace(in.AuthoringMode))
	if mode != "" && mode != domain.AuthoringModeLowCode && mode != domain.AuthoringModeHighCode {
		return RouteResult{}, fmt.Errorf("invalid authoringMode %q: must be %q or %q", in.AuthoringMode, domain.AuthoringModeLowCode, domain.AuthoringModeHighCode)
	}
	projMode := strings.ToLower(strings.TrimSpace(in.ProjectMode))
	if projMode != "" {
		normProj := domain.NormalizeAuthoringMode(projMode)
		if mode != "" && mode != normProj {
			return RouteResult{}, fmt.Errorf("authoringMode %q conflicts with project authoringMode %q", mode, normProj)
		}
		mode = normProj
	}
	if mode == "" {
		mode = domain.AuthoringModeLowCode
	}

	reasons := map[string]string{}
	discoveryAll := false
	for _, rawTopic := range in.Topics {
		t := strings.ToLower(strings.TrimSpace(rawTopic))
		if t == "" {
			continue
		}
		if t == "all" {
			discoveryAll = true
			for _, s := range cat.Skills {
				if s.Name == "engineering-constitution" {
					continue
				}
				reasons[s.Name] = "all-mode metadata-only discovery"
			}
			continue
		}
		mapped, ok := topicSkillMap[t]
		if !ok {
			return RouteResult{}, fmt.Errorf("unknown skill topic %q", rawTopic)
		}
		for _, sName := range mapped {
			if _, exists := byName[sName]; exists {
				reasons[sName] = "explicit topic: " + t
			}
		}
	}

	words := tokenizeWords(in.Task)
	isTrivial := hasOnlyTrivialIntent(words) && len(in.Topics) == 0

	if !discoveryAll && !isTrivial {
		if mode == domain.AuthoringModeHighCode {
			for _, sName := range []string{"highcode-core", "highcode-checkout-handoff", "highcode-verify-before-publish"} {
				if _, exists := byName[sName]; exists {
					reasons[sName] = "highcode workflow core"
				}
			}
			if hasAnyWord(words, "go", "golang", "rust", "cargo", "node", "nodejs", "typescript", "ts", "js", "cli", "library", "worker", "api", "backend", "server", "db", "sql", "database") {
				reasons["highcode-languages"] = "matched highcode language/backend intent"
				reasons["data-logic-architecture"] = "matched backend/data architecture intent"
			}
			if hasAnyWord(words, "video", "media", "ffmpeg", "render", "frame", "audio", "mp4", "webm") {
				reasons["highcode-media-neutral"] = "matched engine-neutral media intent"
			}
		} else if len(words) > 0 && hasAnyWord(words, "studio", "lowcode", "screen", "entity", "flow", "publish", "project", "proyek", "buat", "build", "create") {
			reasons["masih-awam-workspace"] = "lowcode Studio MCP playbook"
		}

		for _, rule := range contextualWordRules {
			if hasAnyWord(words, rule.words...) {
				for _, sName := range rule.skills {
					if _, exists := byName[sName]; exists {
						if _, already := reasons[sName]; !already {
							reasons[sName] = rule.reason
						}
					}
				}
			}
		}
	}

	names := make([]string, 0, len(reasons))
	for name := range reasons {
		names = append(names, name)
	}
	sort.Strings(names)

	recs := make([]RecommendedSkill, 0, len(names))
	metaTokens := 0
	savedTokens := 0
	for _, name := range names {
		entry := byName[name]
		metaTokens += entry.EstimatedMetadataTokens
		savedTokens += entry.EstimatedBodyTokens
		recs = append(recs, RecommendedSkill{
			Name:            entry.Name,
			Description:     entry.Description,
			Mode:            entry.Mode,
			Version:         entry.Version,
			Reason:          reasons[name],
			EstimatedTokens: entry.EstimatedMetadataTokens,
			References:      entry.References,
		})
	}

	hint := "Call skills_get(name) ONLY for the recommended skills your task needs; universal engineering-constitution is already active."
	if len(recs) == 0 {
		hint = "No contextual skills needed for this trivial task; apply universal engineering-constitution and mandatory live research."
	}

	return RouteResult{
		PolicyVersion:      governance.PolicyVersion,
		Constitution:       governance.EngineeringConstitution,
		AuthoringMode:      mode,
		DiscoveryAll:       discoveryAll,
		RecommendedSkills:  recs,
		RoutedSkills:       names,
		Count:              len(recs),
		Budget:             RouteBudget{MetadataTokens: metaTokens, FullTextTokensSaved: savedTokens},
		NextActivationHint: hint,
	}, nil
}

func tokenizeWords(text string) map[string]bool {
	lower := strings.ToLower(text)
	words := map[string]bool{}
	for _, w := range strings.FieldsFunc(lower, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		if w != "" {
			words[w] = true
		}
	}
	return words
}

func hasAnyWord(words map[string]bool, candidates ...string) bool {
	for _, c := range candidates {
		if words[c] {
			return true
		}
	}
	return false
}

func hasOnlyTrivialIntent(words map[string]bool) bool {
	if len(words) == 0 {
		return false
	}
	foundTrivial := false
	for w := range words {
		if trivialIntentWords[w] {
			foundTrivial = true
			break
		}
	}
	if !foundTrivial {
		return false
	}
	// If the prompt also asks to build, design, or implement something substantial, it is not trivial.
	return !hasAnyWord(words, "create", "build", "design", "implement", "buat", "bikin", "rancang", "bangun", "dashboard", "landing", "api", "database")
}
