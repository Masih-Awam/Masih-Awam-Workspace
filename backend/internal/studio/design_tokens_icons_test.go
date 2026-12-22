package studio

import "testing"

func TestUpdateDesignTokensPersistsIconLibraryAndWeight(t *testing.T) {
	doc := map[string]any{
		"elements": []any{},
	}
	lib := "Phosphor"
	weight := "Duotone"
	el, err := UpdateDesignTokens(doc, UpdateDesignTokensInput{
		IconLibrary: &lib,
		IconWeight:  &weight,
	})
	if err != nil {
		t.Fatalf("UpdateDesignTokens failed: %v", err)
	}
	if got, _ := el["iconLibrary"].(string); got != "phosphor" {
		t.Fatalf("expected iconLibrary=phosphor, got %q", got)
	}
	if got, _ := el["iconWeight"].(string); got != "duotone" {
		t.Fatalf("expected iconWeight=duotone, got %q", got)
	}
}
