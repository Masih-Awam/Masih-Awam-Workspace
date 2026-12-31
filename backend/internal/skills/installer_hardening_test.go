package skills

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestExtractSafeTarGzRejectsDecompressedBomb(t *testing.T) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for i := 0; i < 60000; i++ {
		name := fmt.Sprintf("d%05d/", i)
		if err := tw.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeDir, Mode: 0o755}); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := extractSafeTarGz(buf.Bytes()); !errors.Is(err, errBundleDecompressedTooLarge) {
		t.Fatalf("expected decompressed size cap error, got %v", err)
	}
}

func TestInstallBundleTOCTOUSymlinkParentRollback(t *testing.T) {
	bundle := testBundle(t, map[string]string{
		"engineering-constitution/SKILL.md": "ok",
		"alpha/SKILL.md":                    "alpha",
	})
	target := t.TempDir()
	if err := os.MkdirAll(filepath.Join(target, "alpha"), 0o750); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	prevHook := installerTestHook
	t.Cleanup(func() { installerTestHook = prevHook })
	installerTestHook = func(stage string) error {
		if stage == "before-write:alpha/SKILL.md" {
			_ = os.RemoveAll(filepath.Join(target, "alpha"))
			if err := os.Symlink(outside, filepath.Join(target, "alpha")); err != nil {
				return err
			}
		}
		return nil
	}
	if _, err := InstallBundle(bundle, "", target); err == nil {
		t.Fatal("expected symlink swap during commit to fail")
	}
	if _, statErr := os.Stat(filepath.Join(outside, "SKILL.md")); !os.IsNotExist(statErr) {
		t.Fatalf("file escaped through swapped symlink: %v", statErr)
	}
}
