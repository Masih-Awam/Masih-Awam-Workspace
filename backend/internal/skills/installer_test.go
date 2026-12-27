package skills

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
)

func TestAtomicInstallerUpdateAndRollback(t *testing.T) {
	_, bundle, err := LoadDefaultCatalog()
	if err != nil {
		t.Fatalf("LoadDefaultCatalog: %v", err)
	}

	target := t.TempDir()
	// Pre-existing user file should never be removed by managed skill updates.
	userFile := filepath.Join(target, "user-custom-note.md")
	if err := os.WriteFile(userFile, []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}

	// 1. Checksum mismatch must fail before touching targetDir.
	if _, err := InstallBundle(bundle, "0000000000000000000000000000000000000000000000000000000000000000", target); err == nil {
		t.Fatal("expected digest mismatch error")
	}

	// 2. Valid install succeeds.
	res, err := InstallBundle(bundle, "", target)
	if err != nil {
		t.Fatalf("InstallBundle: %v", err)
	}
	if len(res.Installed) == 0 || res.RolledBack {
		t.Fatalf("unexpected install result: %+v", res)
	}
	if _, err := os.Stat(filepath.Join(target, "engineering-constitution", "SKILL.md")); err != nil {
		t.Fatalf("expected engineering-constitution/SKILL.md: %v", err)
	}

	// 3. Simulate an update where an obsolete managed file was previously tracked: scoped removal removes it,
	//    while preserving user-custom-note.md.
	obsoletePath := filepath.Join(target, "obsolete-skill", "SKILL.md")
	_ = os.MkdirAll(filepath.Dir(obsoletePath), 0o750)
	_ = os.WriteFile(obsoletePath, []byte("old"), 0o644)
	manBytes, _ := os.ReadFile(filepath.Join(target, installManifestFile))
	_ = os.WriteFile(filepath.Join(target, installManifestFile), bytes.Replace(manBytes, []byte(`"files": {`), []byte(`"files": {"obsolete-skill/SKILL.md": "abc",`), 1), 0o644)

	res2, err := InstallBundle(bundle, res.BundleDigest, target)
	if err != nil {
		t.Fatalf("InstallBundle update: %v", err)
	}
	if len(res2.Removed) != 1 || res2.Removed[0] != "obsolete-skill/SKILL.md" {
		t.Fatalf("expected obsolete-skill/SKILL.md removed, got %+v", res2.Removed)
	}
	if _, err := os.Stat(userFile); err != nil {
		t.Fatalf("user file was unexpectedly removed: %v", err)
	}

	// 4. Unsafe tar path traversal is rejected.
	var badBuf bytes.Buffer
	gz := gzip.NewWriter(&badBuf)
	tw := tar.NewWriter(gz)
	_ = tw.WriteHeader(&tar.Header{Name: "../escape.txt", Mode: 0o644, Size: 3, Typeflag: tar.TypeReg})
	_, _ = tw.Write([]byte("bad"))
	_ = tw.Close()
	_ = gz.Close()
	if _, err := InstallBundle(badBuf.Bytes(), "", target); err == nil {
		t.Fatal("expected path traversal tar bundle to be rejected")
	}

	// 5. Corrupt gzip and symlink tar entry are rejected.
	if _, err := InstallBundle([]byte("not-gzip"), "", target); err == nil {
		t.Fatal("expected corrupt gzip error")
	}
	var symBuf bytes.Buffer
	gz2 := gzip.NewWriter(&symBuf)
	tw2 := tar.NewWriter(gz2)
	_ = tw2.WriteHeader(&tar.Header{Name: "evil-link", Mode: 0o777, Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"})
	_ = tw2.Close()
	_ = gz2.Close()
	if _, err := InstallBundle(symBuf.Bytes(), "", target); err == nil {
		t.Fatal("expected symlink tar bundle to be rejected")
	}

	// 6. Validator & Registry negative cases.
	if SkillMode("highcode") == "" || SkillMode("unknown") == "" {
		t.Fatal("expected non-empty SkillMode strings")
	}
	for _, badSkill := range []string{
		"no frontmatter",
		"---\nname: \"\"\ndescription: d\n---\nbody",
		"---\nname: valid-name\n---\nbody",
	} {
		if _, err := ParseAndValidateSkill("bad", []byte(badSkill), nil); err == nil {
			t.Fatalf("expected ParseAndValidateSkill error for %q", badSkill)
		}
	}
	badFS := t.TempDir()
	_ = os.MkdirAll(filepath.Join(badFS, "broken"), 0o750)
	_ = os.WriteFile(filepath.Join(badFS, "broken", "SKILL.md"), []byte("no frontmatter"), 0o600)
	if _, _, err := BuildCatalogFromFS(os.DirFS(badFS)); err == nil {
		t.Fatal("expected BuildCatalogFromFS error for invalid SKILL.md")
	}
}
