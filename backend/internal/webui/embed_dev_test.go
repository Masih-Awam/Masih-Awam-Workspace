//go:build mawam_dev

package webui

import "testing"

func TestDevBuildHasNoEmbeddedProductionSPA(t *testing.T) {
	if !developmentBuild {
		t.Fatal("expected development build marker")
	}
	if got, ok := DistFS(); ok || got != nil {
		t.Fatalf("dev build must not expose embedded production SPA, got (%v, %v)", got, ok)
	}
}
