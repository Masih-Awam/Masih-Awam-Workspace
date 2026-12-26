package mcpserver

import (
	"context"
	"io/fs"
	"slices"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/webui"
)

func TestRouteSkillNames(t *testing.T) {
	landing := routeSkillNames("Recreate https://linear.app/ Home 1:1 with GSAP and SVG", nil)
	for _, want := range []string{"svg-design-mastery", "art-direction-image-prompting", "gsap-motion", "accessibility-responsive-audit", "design-system-tokens", "visual-qa-self-review"} {
		if !slices.Contains(landing, want) {
			t.Fatalf("landing route missing %q: %v", want, landing)
		}
	}

	dash := routeSkillNames("IoT telemetry dashboard in Fluent style", nil)
	for _, want := range []string{"data-visualization-dashboards", "data-logic-architecture", "product-scoping-requirements"} {
		if !slices.Contains(dash, want) {
			t.Fatalf("dashboard route missing %q: %v", want, dash)
		}
	}

	three := routeSkillNames("Interactive product viewer", []string{"3d", "svg"})
	for _, want := range []string{"threejs-3d-scenes", "svg-design-mastery"} {
		if !slices.Contains(three, want) {
			t.Fatalf("3d+svg route missing %q: %v", want, three)
		}
	}

	all := routeSkillNames("anything", []string{"all"})
	if len(all) != len(allCompanionSkills) {
		t.Fatalf("expected %d skills for 'all', got %d", len(allCompanionSkills), len(all))
	}
}

func TestRoutedSkillsExistInWebuiSkillsFS(t *testing.T) {
	skillsFS, err := webui.SkillsFS()
	if err != nil {
		t.Fatalf("SkillsFS error: %v", err)
	}
	for _, name := range allCompanionSkills {
		data, err := fs.ReadFile(skillsFS, name+"/SKILL.md")
		if err != nil || len(data) == 0 {
			t.Fatalf("missing or empty %s/SKILL.md: err=%v", name, err)
		}
	}
	for _, name := range highCodeSkills {
		data, err := fs.ReadFile(skillsFS, name+"/SKILL.md")
		if err != nil || len(data) == 0 {
			t.Fatalf("missing or empty high-code %s/SKILL.md: err=%v", name, err)
		}
	}
	_ = context.Background()
}

func TestHighCodeSkillRouting(t *testing.T) {
	// High-Code Go CLI should route to highcode-core, highcode-checkout-handoff, highcode-languages (NOT visual Low-Code skills)
	goCLI := routeSkillNamesForMode("highcode", "Build a Go CLI tool", nil)
	for _, want := range []string{"highcode-core", "highcode-checkout-handoff", "highcode-languages"} {
		if !slices.Contains(goCLI, want) {
			t.Fatalf("highcode Go CLI missing %q: %v", want, goCLI)
		}
	}
	if slices.Contains(goCLI, "anti-ai-slop") || slices.Contains(goCLI, "design-system-tokens") {
		t.Fatalf("highcode Go CLI should not force Low-Code visual core skills: %v", goCLI)
	}

	// Generic video in High-Code must route to highcode-media-neutral and NOT force Remotion
	vid := routeSkillNamesForMode("highcode", "Render procedural video frames with ffmpeg", nil)
	if !slices.Contains(vid, "highcode-media-neutral") {
		t.Fatalf("expected highcode-media-neutral, got %v", vid)
	}
	if slices.Contains(vid, "remotion-programmatic-video") {
		t.Fatalf("generic video must not force remotion-programmatic-video: %v", vid)
	}

	// High-Code React + GSAP + Three.js frontend task routes full design, UX, motion, and 3D skills
	fe3d := routeSkillNamesForMode("highcode", "Build React frontend with GSAP motion and Three.js 3D", nil)
	for _, want := range []string{
		"highcode-core",
		"highcode-verify-before-publish",
		"anti-ai-slop",
		"frontend-design-craft",
		"ui-layout-composition",
		"ux-copywriting-microcopy",
		"accessibility-responsive-audit",
		"gsap-motion",
		"threejs-3d-scenes",
		"visual-qa-self-review",
	} {
		if !slices.Contains(fe3d, want) {
			t.Fatalf("highcode frontend+3D missing %q: %v", want, fe3d)
		}
	}

	// High-Code ERP/dashboard task routes dashboard, usability, and data-logic skills
	dash := routeSkillNamesForMode("highcode", "Build an ERP analytics dashboard with tables", nil)
	for _, want := range []string{"data-visualization-dashboards", "ux-usability-flow-architecture", "data-logic-architecture"} {
		if !slices.Contains(dash, want) {
			t.Fatalf("highcode dashboard missing %q: %v", want, dash)
		}
	}
}
