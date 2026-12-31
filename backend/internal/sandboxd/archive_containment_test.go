package sandboxd

import (
	"archive/tar"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type tarEntry struct {
	hdr  tar.Header
	body string
}

func buildTestTar(t *testing.T, entries []tarEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, e := range entries {
		hdr := e.hdr
		if hdr.Typeflag == tar.TypeReg {
			hdr.Size = int64(len(e.body))
		}
		if err := tw.WriteHeader(&hdr); err != nil {
			t.Fatal(err)
		}
		if hdr.Typeflag == tar.TypeReg {
			if _, err := tw.Write([]byte(e.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestExtractTarRejectsPreexistingSymlinkParent(t *testing.T) {
	outside := t.TempDir()
	dst := filepath.Join(t.TempDir(), "runtime")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dst, "out")); err != nil {
		t.Fatal(err)
	}
	payload := buildTestTar(t, []tarEntry{
		{hdr: tar.Header{Name: "node-v26/out/evil.txt", Typeflag: tar.TypeReg, Mode: 0o644}, body: "escaped"},
	})
	err := extractTarSafely(bytes.NewReader(payload), dst, 1, 1<<20)
	if !errors.Is(err, ErrToolchainExtractUnsafe) {
		t.Fatalf("expected ErrToolchainExtractUnsafe for pre-existing symlink parent, got %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(outside, "evil.txt")); !os.IsNotExist(statErr) {
		t.Fatalf("file escaped through pre-existing symlink: %v", statErr)
	}
}

func TestExtractTarRejectsWriteThroughArchiveSymlink(t *testing.T) {
	dst := filepath.Join(t.TempDir(), "runtime")
	payload := buildTestTar(t, []tarEntry{
		{hdr: tar.Header{Name: "node-v26/real", Typeflag: tar.TypeDir, Mode: 0o755}},
		{hdr: tar.Header{Name: "node-v26/out", Typeflag: tar.TypeSymlink, Linkname: "real"}},
		{hdr: tar.Header{Name: "node-v26/out/evil.txt", Typeflag: tar.TypeReg, Mode: 0o644}, body: "escaped"},
	})
	err := extractTarSafely(bytes.NewReader(payload), dst, 1, 1<<20)
	if !errors.Is(err, ErrToolchainExtractUnsafe) {
		t.Fatalf("expected ErrToolchainExtractUnsafe when writing through archive symlink, got %v", err)
	}
}

func TestExtractZipRejectsPreexistingSymlinkParent(t *testing.T) {
	outside := t.TempDir()
	dst := filepath.Join(t.TempDir(), "runtime")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dst, "out")); err != nil {
		t.Fatal(err)
	}
	archive := writeTestZip(t, []zipEntry{
		{name: "node-v26/out/evil.txt", body: "escaped", mode: 0o644},
	})
	err := extractZipArchive(archive, dst, 1, 1<<20)
	if !errors.Is(err, ErrToolchainExtractUnsafe) {
		t.Fatalf("expected ErrToolchainExtractUnsafe for pre-existing symlink parent, got %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(outside, "evil.txt")); !os.IsNotExist(statErr) {
		t.Fatalf("file escaped through pre-existing symlink: %v", statErr)
	}
}
