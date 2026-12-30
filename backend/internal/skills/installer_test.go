package skills

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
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

	// 3. Simulate an update where an obsolete managed file was previously tracked with a matching digest:
	//    scoped removal removes it, while preserving user-custom-note.md.
	obsoletePath := filepath.Join(target, "obsolete-skill", "SKILL.md")
	_ = os.MkdirAll(filepath.Dir(obsoletePath), 0o750)
	obsoleteData := []byte("old")
	_ = os.WriteFile(obsoletePath, obsoleteData, 0o644)
	oldSum := sha256.Sum256(obsoleteData)
	manPath := filepath.Join(target, installManifestFile)
	manBytes, _ := os.ReadFile(manPath)
	var injected InstallManifest
	if err := json.Unmarshal(manBytes, &injected); err != nil {
		t.Fatal(err)
	}
	injected.Files["obsolete-skill/SKILL.md"] = hex.EncodeToString(oldSum[:])
	manBytes, _ = json.Marshal(injected)
	_ = os.WriteFile(manPath, manBytes, 0o644)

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

func testBundle(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for rel, content := range files {
		hdr := &tar.Header{Name: rel, Mode: 0o644, Size: int64(len(content)), Typeflag: tar.TypeReg}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestInstallerOwnershipConflictsAndSafety(t *testing.T) {
	base := map[string]string{
		"engineering-constitution/SKILL.md": "---\nname: engineering-constitution\ndescription: x\n---\nbody\n",
		"alpha/SKILL.md":                    "alpha-v1",
	}
	bundle := testBundle(t, base)
	target := t.TempDir()

	// User-owned collision must fail before modifying anything and preserve user bytes.
	userPath := filepath.Join(target, "alpha", "SKILL.md")
	_ = os.MkdirAll(filepath.Dir(userPath), 0o750)
	_ = os.WriteFile(userPath, []byte("mine"), 0o600)
	res, err := InstallBundle(bundle, "", target)
	if !errors.Is(err, ErrInstallConflict) {
		t.Fatalf("expected ErrInstallConflict, got %v", err)
	}
	if res.RolledBack || len(res.Conflicts) != 1 || res.Conflicts[0].Kind != "user_owned_collision" {
		t.Fatalf("unexpected conflict result: %+v", res)
	}
	if data, _ := os.ReadFile(userPath); string(data) != "mine" {
		t.Fatalf("user file modified: %q", data)
	}
	if _, err := os.Stat(filepath.Join(target, "engineering-constitution", "SKILL.md")); !os.IsNotExist(err) {
		t.Fatalf("partial install occurred on conflict: %v", err)
	}

	// Install into clean dir, then modify a managed file -> conflict preserves it.
	clean := t.TempDir()
	if _, err := InstallBundle(bundle, "", clean); err != nil {
		t.Fatalf("clean install: %v", err)
	}
	alpha := filepath.Join(clean, "alpha", "SKILL.md")
	_ = os.WriteFile(alpha, []byte("user-edited"), 0o600)
	v2 := testBundle(t, map[string]string{
		"engineering-constitution/SKILL.md": base["engineering-constitution/SKILL.md"],
		"alpha/SKILL.md":                    "alpha-v2",
		"beta/SKILL.md":                     "beta-v1",
	})
	res2, err := InstallBundle(v2, "", clean)
	if !errors.Is(err, ErrInstallConflict) || len(res2.Conflicts) != 1 || res2.Conflicts[0].Kind != "user_owned_collision" && res2.Conflicts[0].Kind != "modified_managed_file" {
		t.Fatalf("expected modified managed conflict, got %+v err=%v", res2, err)
	}
	if data, _ := os.ReadFile(alpha); string(data) != "user-edited" {
		t.Fatalf("modified managed file overwritten: %q", data)
	}
	if _, err := os.Stat(filepath.Join(clean, "beta", "SKILL.md")); !os.IsNotExist(err) {
		t.Fatalf("unexpected partial install of beta: %v", err)
	}
}

func TestInstallerPreservesModifiedObsoleteAndIdempotentReinstall(t *testing.T) {
	v1 := testBundle(t, map[string]string{
		"engineering-constitution/SKILL.md": "const",
		"old/SKILL.md":                      "old-managed",
	})
	target := t.TempDir()
	r1, err := InstallBundle(v1, "", target)
	if err != nil || r1.RolledBack {
		t.Fatalf("v1 install: %+v %v", r1, err)
	}
	// Idempotent reinstall does not conflict with its own managed files.
	if r2, err := InstallBundle(v1, "", target); err != nil || r2.RolledBack {
		t.Fatalf("idempotent reinstall: %+v %v", r2, err)
	}
	// Modify obsolete managed file; next bundle omits it -> preserved and reported, not deleted.
	oldPath := filepath.Join(target, "old", "SKILL.md")
	_ = os.WriteFile(oldPath, []byte("user-tweak"), 0o600)
	v2 := testBundle(t, map[string]string{"engineering-constitution/SKILL.md": "const"})
	r3, err := InstallBundle(v2, "", target)
	if err != nil {
		t.Fatalf("v2 install: %v", err)
	}
	if len(r3.Removed) != 0 || len(r3.Preserved) != 1 || r3.Preserved[0] != "old/SKILL.md" {
		t.Fatalf("expected modified obsolete preserved, got %+v", r3)
	}
	if data, _ := os.ReadFile(oldPath); string(data) != "user-tweak" {
		t.Fatalf("modified obsolete deleted or changed: %q", data)
	}
}

func TestInstallerRejectsCorruptManifestAndUnsafeArchives(t *testing.T) {
	bundle := testBundle(t, map[string]string{"engineering-constitution/SKILL.md": "const"})
	target := t.TempDir()
	_ = os.WriteFile(filepath.Join(target, installManifestFile), []byte("{not json"), 0o644)
	if _, err := InstallBundle(bundle, "", target); !errors.Is(err, ErrInvalidManifest) {
		t.Fatalf("expected ErrInvalidManifest, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(target, "engineering-constitution")); !os.IsNotExist(err) {
		t.Fatalf("install modified target despite corrupt manifest: %v", err)
	}

	badManifest := `{"bundleDigest":"x","files":{"../escape":"` + strings.Repeat("a", 64) + `"}}`
	_ = os.WriteFile(filepath.Join(target, installManifestFile), []byte(badManifest), 0o644)
	if _, err := InstallBundle(bundle, "", target); !errors.Is(err, ErrInvalidManifest) {
		t.Fatalf("expected unsafe manifest path rejection, got %v", err)
	}

	// Duplicate entries and case-fold collisions are rejected.
	dup := testBundle(t, map[string]string{"engineering-constitution/SKILL.md": "a"})
	// Build a raw archive with duplicate entries manually.
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, name := range []string{"engineering-constitution/SKILL.md", "engineering-constitution/SKILL.md"} {
		_ = tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: 1, Typeflag: tar.TypeReg})
		_, _ = tw.Write([]byte("a"))
	}
	_ = tw.Close()
	_ = gz.Close()
	if _, err := InstallBundle(buf.Bytes(), "", t.TempDir()); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("expected duplicate tar entry rejection, got %v", err)
	}
	caseFold := testBundle(t, map[string]string{
		"engineering-constitution/SKILL.md": "a",
		"Alpha/SKILL.md":                    "a",
		"alpha/SKILL.md":                    "b",
	})
	if _, err := InstallBundle(caseFold, "", t.TempDir()); err == nil || !strings.Contains(err.Error(), "case-fold") {
		t.Fatalf("expected case-fold collision rejection, got %v", err)
	}
	_ = dup
}

func TestInstallerInterruptedInstallRollsBackAndRecovers(t *testing.T) {
	v1 := testBundle(t, map[string]string{"engineering-constitution/SKILL.md": "v1"})
	target := t.TempDir()
	if _, err := InstallBundle(v1, "", target); err != nil {
		t.Fatal(err)
	}
	v2 := testBundle(t, map[string]string{
		"engineering-constitution/SKILL.md": "v2",
		"new/SKILL.md":                      "new",
	})
	installerTestHook = func(stage string) error {
		if stage == "before-write:new/SKILL.md" {
			return errors.New("simulated crash")
		}
		return nil
	}
	defer func() { installerTestHook = nil }()
	res, err := InstallBundle(v2, "", target)
	if err == nil || !res.RolledBack {
		t.Fatalf("expected interrupted install rollback, got %+v err=%v", res, err)
	}
	if data, _ := os.ReadFile(filepath.Join(target, "engineering-constitution", "SKILL.md")); string(data) != "v1" {
		t.Fatalf("rollback did not restore v1: %q", data)
	}
	if _, err := os.Stat(filepath.Join(target, "new", "SKILL.md")); !os.IsNotExist(err) {
		t.Fatalf("rollback left new file: %v", err)
	}
	// Stale stage directory from a crash is recoverable without touching managed files.
	_ = os.MkdirAll(filepath.Join(target, ".mawam-skills-stage-stale", "x"), 0o700)
	if err := RecoverInterruptedInstall(target); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(target, ".mawam-skills-stage-stale")); !os.IsNotExist(err) {
		t.Fatalf("stale stage not cleaned: %v", err)
	}
	if data, _ := os.ReadFile(filepath.Join(target, "engineering-constitution", "SKILL.md")); string(data) != "v1" {
		t.Fatalf("recovery touched managed file: %q", data)
	}
}
