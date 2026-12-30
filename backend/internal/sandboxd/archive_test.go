package sandboxd

import (
	"archive/zip"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type zipEntry struct {
	name string
	body string
	mode os.FileMode
}

func writeTestZip(t *testing.T, entries []zipEntry) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "test.zip")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for _, e := range entries {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		if e.mode != 0 {
			h.SetMode(e.mode)
		}
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(e.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestExtractZipArchiveStripsAndExtracts(t *testing.T) {
	p := writeTestZip(t, []zipEntry{
		{name: "node-v26.15.1-win-x64/", mode: os.ModeDir | 0o755},
		{name: "node-v26.15.1-win-x64/node.exe", body: "MZ-binary", mode: 0o755},
		{name: "node-v26.15.1-win-x64/node_modules/npm/bin/npm-cli.js", body: "console.log('npm')"},
	})
	dst := filepath.Join(t.TempDir(), "runtime")
	if err := extractZipArchive(p, dst, 1, 1<<20); err != nil {
		t.Fatalf("extract: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dst, "node.exe"))
	if err != nil || string(got) != "MZ-binary" {
		t.Fatalf("node.exe = %q, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(dst, "node_modules", "npm", "bin", "npm-cli.js")); err != nil {
		t.Fatalf("nested npm-cli.js: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, "node-v26.15.1-win-x64")); !os.IsNotExist(err) {
		t.Fatalf("stripped prefix directory should not exist: %v", err)
	}
}

func TestExtractZipArchiveRejectsUnsafeArchives(t *testing.T) {
	cases := []struct {
		name    string
		entries []zipEntry
		max     int64
		strip   int
	}{
		{"parent traversal", []zipEntry{{name: "root/../../evil.txt", body: "x"}}, 1 << 20, 0},
		{"backslash traversal", []zipEntry{{name: `root\..\..\evil.txt`, body: "x"}}, 1 << 20, 0},
		{"absolute path", []zipEntry{{name: "/tmp/evil.txt", body: "x"}}, 1 << 20, 0},
		{"drive path", []zipEntry{{name: "C:/evil.txt", body: "x"}}, 1 << 20, 0},
		{"symlink entry", []zipEntry{{name: "root/link", body: "/etc/passwd", mode: os.ModeSymlink | 0o777}}, 1 << 20, 0},
		{"exceeds size bound", []zipEntry{{name: "root/big.bin", body: strings.Repeat("a", 4096)}}, 1024, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := writeTestZip(t, tc.entries)
			dst := filepath.Join(t.TempDir(), "out")
			err := extractZipArchive(p, dst, tc.strip, tc.max)
			if err == nil {
				t.Fatalf("expected extraction to fail")
			}
			if !errors.Is(err, ErrToolchainExtractUnsafe) {
				t.Fatalf("expected ErrToolchainExtractUnsafe, got %v", err)
			}
			if _, statErr := os.Stat(filepath.Join(filepath.Dir(dst), "evil.txt")); statErr == nil {
				t.Fatalf("traversal target was written outside destination")
			}
		})
	}
}
