package codegen

import (
	"archive/zip"
	"bytes"
	"sort"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

// BuildZIP creates a deterministic ZIP archive from the given generated files.
func BuildZIP(files []toolchain.File) ([]byte, error) {
	sorted := make([]toolchain.File, len(files))
	copy(sorted, files)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Path < sorted[j].Path })

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range sorted {
		w, err := zw.Create(f.Path)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write([]byte(f.Content)); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
