package skills

import (
	"encoding/json"
	"io/fs"
	"slices"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/webui"
)

func TestLazyRouterIntentsAndErrors(t *testing.T) {
	cat, _, err := LoadDefaultCatalog()
	if err != nil {
		t.Fatalf("LoadDefaultCatalog: %v", err)
	}

	// 1. Typo / trivial tasks (English & Indonesian) load 0 contextual skills.
	for _, prompt := range []string{
		"Fix typo in header label",
		"Perbaiki typo pada tombol simpan",
	} {
		res, err := Route(cat, RouteInput{Task: prompt, AuthoringMode: ModeLowCode})
		if err != nil {
			t.Fatalf("Route(%q): %v", prompt, err)
		}
		if res.Count != 0 {
			t.Fatalf("trivial prompt %q should load 0 contextual skills, got %v", prompt, res.RoutedSkills)
		}
		if res.Constitution == "" || res.PolicyVersion == "" {
			t.Fatal("universal constitution must stay active even for trivial tasks")
		}
	}

	// 2. Substring false positive guard ("android" contains "id", "heroic" contains "hero", "image" not in "imagine").
	fp, err := Route(cat, RouteInput{Task: "Imagine a heroic background process", AuthoringMode: ModeLowCode})
	if err != nil {
		t.Fatalf("Route false positive check: %v", err)
	}
	if slices.Contains(fp.RoutedSkills, "svg-design-mastery") || slices.Contains(fp.RoutedSkills, "art-direction-image-prompting") {
		t.Fatalf("substring false positive triggered: %v", fp.RoutedSkills)
	}

	// 3. Indonesian dashboard prompt routes dashboard & usability skills.
	indoDash, err := Route(cat, RouteInput{Task: "Buat dasbor analitik ERP dengan grafik dan tabel", AuthoringMode: ModeLowCode})
	if err != nil {
		t.Fatalf("Route Indonesian dashboard: %v", err)
	}
	for _, want := range []string{"data-visualization-dashboards", "ux-usability-flow-architecture"} {
		if !slices.Contains(indoDash.RoutedSkills, want) {
			t.Fatalf("Indonesian dashboard missing %q: %v", want, indoDash.RoutedSkills)
		}
	}

	// 4. Invalid mode, mode conflict, and unknown topic fail clearly.
	if _, err := Route(cat, RouteInput{Task: "test", AuthoringMode: "nocode"}); err == nil {
		t.Fatal("expected error for invalid authoringMode")
	}
	if _, err := Route(cat, RouteInput{Task: "test", AuthoringMode: ModeLowCode, ProjectMode: ModeHighCode}); err == nil {
		t.Fatal("expected error for conflicting authoringMode vs ProjectMode")
	}
	if _, err := Route(cat, RouteInput{Task: "test", Topics: []string{"nonexistent-topic"}}); err == nil {
		t.Fatal("expected error for unknown topic")
	}

	// 5. "all" returns metadata-only discovery without full SKILL.md bodies.
	allRes, err := Route(cat, RouteInput{Task: "discover", Topics: []string{"all"}})
	if err != nil {
		t.Fatalf("Route all: %v", err)
	}
	if !allRes.DiscoveryAll || allRes.Count < 20 || allRes.Budget.FullTextTokensSaved <= allRes.Budget.MetadataTokens {
		t.Fatalf("unexpected all discovery result: count=%d budget=%+v", allRes.Count, allRes.Budget)
	}

	// 6. Missing required universal constitution fails closed.
	brokenCat := Catalog{Skills: []Entry{{Name: "anti-ai-slop", Description: "x"}}}
	if _, err := Route(brokenCat, RouteInput{Task: "ui"}); err == nil {
		t.Fatal("expected fail-closed error when engineering-constitution is missing")
	}
}

func TestLazyLoadingBenchmarkVsEagerBaseline(t *testing.T) {
	cat, _, err := LoadDefaultCatalog()
	if err != nil {
		t.Fatalf("LoadDefaultCatalog: %v", err)
	}
	skillsFS, err := webui.SkillsFS()
	if err != nil {
		t.Fatalf("SkillsFS: %v", err)
	}

	// Measure baseline eager full-text dump (10 Low-Code core skills concatenated).
	eagerCore := []string{
		"competitive-research-teardown", "product-scoping-requirements", "data-logic-architecture",
		"design-system-tokens", "anti-ai-slop", "ui-layout-composition", "frontend-design-craft",
		"ux-copywriting-microcopy", "ux-usability-flow-architecture", "visual-qa-self-review",
	}
	eagerBytes := 0
	for _, name := range eagerCore {
		raw, _ := fs.ReadFile(skillsFS, name+"/SKILL.md")
		eagerBytes += len(raw)
	}
	eagerTokens := (eagerBytes + 3) / 4

	prompts := []struct {
		label string
		input RouteInput
	}{
		{"typo", RouteInput{Task: "Fix typo in README", AuthoringMode: ModeLowCode}},
		{"backend-only", RouteInput{Task: "Build Go REST API with SQL database", AuthoringMode: ModeHighCode}},
		{"ui", RouteInput{Task: "Create login screen UI with Tailwind", AuthoringMode: ModeLowCode}},
		{"dashboard", RouteInput{Task: "Build ERP analytics dashboard with charts", AuthoringMode: ModeLowCode}},
		{"media", RouteInput{Task: "Render video frames with ffmpeg", AuthoringMode: ModeHighCode}},
		{"indonesian", RouteInput{Task: "Perbaiki typo pada halaman login", AuthoringMode: ModeLowCode}},
	}

	for _, p := range prompts {
		start := time.Now()
		res, err := Route(cat, p.input)
		elapsed := time.Since(start)
		if err != nil {
			t.Fatalf("benchmark %s: %v", p.label, err)
		}
		encoded, _ := json.Marshal(res)
		lazyTokens := (len(encoded) + 3) / 4
		t.Logf("BENCHMARK %-12s skills=%2d responseBytes=%5d (~%4d tok) vs eagerBaselineBytes=%5d (~%4d tok) latency=%s",
			p.label, res.Count, len(encoded), lazyTokens, eagerBytes, eagerTokens, elapsed)
		if len(encoded) >= eagerBytes {
			t.Fatalf("lazy metadata response (%d B) should be smaller than eager dump (%d B)", len(encoded), eagerBytes)
		}
	}
}
