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
	_ = context.Background()
}
