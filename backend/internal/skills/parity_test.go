package skills

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestCanonicalSkillsParityAndSpecConformance(t *testing.T) {
	cat, bundle, err := LoadDefaultCatalog()
	if err != nil {
		t.Fatalf("LoadDefaultCatalog: %v", err)
	}
	if cat.SkillCount < 24 || len(bundle) == 0 || len(cat.BundleDigest) != 64 {
		t.Fatalf("unexpected catalog: count=%d digest=%s bundleLen=%d", cat.SkillCount, cat.BundleDigest, len(bundle))
	}

	// Verify deterministic bundle reproducibility.
	_, bundle2, err := LoadDefaultCatalog()
	if err != nil {
		t.Fatalf("second LoadDefaultCatalog: %v", err)
	}
	if string(bundle) != string(bundle2) {
		t.Fatal("skills bundle is not deterministic across repeated builds")
	}

	// Verify zero drift between root skills/ and backend/internal/webui/skills/.
	rootSkills := filepath.Join("..", "..", "..", "skills")
	webuiSkills := filepath.Join("..", "webui", "skills")

	rootFS := os.DirFS(rootSkills)
	webuiFS := os.DirFS(webuiSkills)

	rootFiles := map[string]string{}
	_ = fs.WalkDir(rootFS, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || p == "." {
			return err
		}
		raw, rErr := fs.ReadFile(rootFS, p)
		if rErr != nil {
			return rErr
		}
		rootFiles[p] = string(raw)
		return nil
	})
	webuiFiles := map[string]string{}
	_ = fs.WalkDir(webuiFS, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || p == "." {
			return err
		}
		raw, rErr := fs.ReadFile(webuiFS, p)
		if rErr != nil {
			return rErr
		}
		webuiFiles[p] = string(raw)
		return nil
	})

	if len(rootFiles) != len(webuiFiles) {
		t.Fatalf("skills tree drift: root has %d files, webui/skills has %d files", len(rootFiles), len(webuiFiles))
	}
	for p, content := range rootFiles {
		if webuiFiles[p] != content {
			t.Fatalf("skills tree drift on %s", p)
		}
	}

	// Verify frontmatter bounds and progressive-disclosure limits.
	for _, entry := range cat.Skills {
		if entry.Lines > MaxSkillLines {
			t.Fatalf("skill %s exceeds %d lines (%d)", entry.Name, MaxSkillLines, entry.Lines)
		}
		if entry.EstimatedMetadataTokens > 250 {
			t.Fatalf("skill %s metadata tokens too large: %d", entry.Name, entry.EstimatedMetadataTokens)
		}
	}
}
