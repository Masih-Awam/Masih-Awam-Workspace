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
}
