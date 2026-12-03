package codegen

import (
	"archive/zip"
	"bytes"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func TestBuildZIP(t *testing.T) {
	files := []toolchain.File{
		{Path: "README.md", Content: "# Hello\n"},
		{Path: "src/index.ts", Content: "export const ok = true;\n"},
	}
	zipBytes, err := BuildZIP(files)
	if err != nil {
		t.Fatalf("BuildZIP failed: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil || len(zr.File) != len(files) {
		t.Fatalf("invalid zip: err=%v count=%d", err, len(zr.File))
	}
}
