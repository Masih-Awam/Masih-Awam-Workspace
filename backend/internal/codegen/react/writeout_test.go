package react

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
)

// TestWriteGeneratedProject writes the generated project of the JSON file in GEN_FROM into GEN_DIR, so its own
// install, lint, typecheck, tests and build can be run. It does nothing unless both are set.
func TestWriteGeneratedProject(t *testing.T) {
	from, dir := os.Getenv("GEN_FROM"), os.Getenv("GEN_DIR")
	if from == "" || dir == "" {
		t.Skip("GEN_FROM and GEN_DIR are not set")
	}
	raw, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := ir.ParseProjectJSON("sample", string(raw))
	if err != nil {
		t.Fatal(err)
	}
	files, err := Generate(proj)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		path := filepath.Join(dir, f.Path)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(f.Content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
