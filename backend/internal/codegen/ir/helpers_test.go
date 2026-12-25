package ir

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBiomeConfigDoesNotSpellOutTheDeprecatedRecommendedField(t *testing.T) {
	cfg := EmitBiomeConfig()
	if strings.Contains(cfg, `"recommended"`) {
		t.Fatalf("the deprecated recommended field must not be written (Biome prints a notice that hides real diagnostics):\n%s", cfg)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(cfg), &parsed); err != nil {
		t.Fatalf("the config is not JSON: %v", err)
	}
	linter, _ := parsed["linter"].(map[string]any)
	if linter["enabled"] != true {
		t.Fatalf("the linter stays enabled: %v", linter)
	}
	if parsed["$schema"] != "https://biomejs.dev/schemas/1.9.4/schema.json" {
		t.Fatalf("generated Biome schema must match the pinned CLI: %v", parsed["$schema"])
	}
	files, _ := parsed["files"].(map[string]any)
	if _, ok := files["includes"]; ok {
		t.Fatal("Biome 2 files.includes must not be emitted for the pinned 1.9.4 CLI")
	}
	if _, ok := files["ignore"]; !ok {
		t.Fatal("expected Biome 1.9-compatible files.ignore")
	}
	if strings.Contains(cfg, `"tailwindDirectives"`) || strings.Contains(cfg, `"noDescendingSpecificity"`) || strings.Contains(cfg, `"noImportantStyles"`) {
		t.Fatalf("generated config contains Biome 2-only settings:\n%s", cfg)
	}
	if strings.Contains(cfg, `"noStaticElementInteractions"`) {
		t.Fatalf("generated config contains a11y rule unavailable in Biome 1.9:\n%s", cfg)
	}
}
