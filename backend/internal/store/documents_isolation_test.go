package store_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The library holds text written by an AI that read web pages. It must never reach what is generated or published, so
// the packages that generate, build, run and publish projects must not know the document library exists.
func TestGenerationAndPublishingNeverTouchTheDocumentLibrary(t *testing.T) {
	for _, dir := range []string{"codegen", "sandbox", "sandboxd", "toolchain", "projectdb", "connector"} {
		root := filepath.Join("..", dir)
		err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			raw, readErr := os.ReadFile(path)
			if readErr != nil {
				return readErr
			}
			for _, banned := range []string{"domain.Document", "SaveDocument", "ListDocuments", "DocumentByID", "DocumentStore"} {
				if strings.Contains(string(raw), banned) {
					t.Errorf("%s mentions %s: documents must stay out of generation and publishing", path, banned)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("%s: %v", dir, err)
		}
	}
}
