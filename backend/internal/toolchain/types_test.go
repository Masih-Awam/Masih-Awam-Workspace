package toolchain

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestNodeTypesVersionAndPackageJSONDeps(t *testing.T) {
	if got := NodeTypesVersion(); got != "26" {
		t.Fatalf("NodeTypesVersion() = %q, want 26", got)
	}
	withTypes := PackageJSONDeps(true, []string{"vitest"}, []string{"react"})
	if !strings.Contains(withTypes, `"@types/node": "26"`) || !strings.Contains(withTypes, `"vitest": "latest"`) || !strings.Contains(withTypes, `"react": "latest"`) {
		t.Fatalf("unexpected PackageJSONDeps with types: %s", withTypes)
	}
	withoutTypes := PackageJSONDeps(false, []string{"typescript"})
	if strings.Contains(withoutTypes, "@types/node") || !strings.Contains(withoutTypes, `"typescript": "latest"`) {
		t.Fatalf("unexpected PackageJSONDeps without types: %s", withoutTypes)
	}
}

func TestFileBytesAndIsBinary(t *testing.T) {
	txt := File{Path: "src/app.ts", Content: "hello"}
	if txt.IsBinary() || string(txt.Bytes()) != "hello" {
		t.Fatalf("unexpected text file behavior: binary=%v bytes=%q", txt.IsBinary(), txt.Bytes())
	}

	raw := []byte{0x01, 0x02, 0xff}
	bin := File{Path: "logo.bin", Content: base64.StdEncoding.EncodeToString(raw), Encoding: "base64"}
	if !bin.IsBinary() || string(bin.Bytes()) != string(raw) {
		t.Fatalf("unexpected binary file behavior: binary=%v bytes=%v", bin.IsBinary(), bin.Bytes())
	}

	corrupt := File{Path: "bad.bin", Content: "!!!not-base64!!!", Encoding: "base64"}
	if !corrupt.IsBinary() || string(corrupt.Bytes()) != "!!!not-base64!!!" {
		t.Fatalf("corrupt base64 fallback failed: %q", corrupt.Bytes())
	}
}
