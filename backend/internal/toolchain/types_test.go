package toolchain

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestNodeTypesVersionAndPackageJSONDeps(t *testing.T) {
	if got := NodeTypesVersion(); !strings.HasPrefix(got, "26.") || !IsExactSemver(got) {
		t.Fatalf("NodeTypesVersion() = %q, want exact 26.x.y", got)
	}
	withTypes := PackageJSONDeps(true, []string{"vitest"}, []string{"react"})
	wantTypes := `"@types/node": "` + NodeTypesVersion() + `"`
	wantVitest := `"vitest": "` + PinnedVersions["vitest"] + `"`
	wantReact := `"react": "` + PinnedVersions["react"] + `"`
	if !strings.Contains(withTypes, wantTypes) || !strings.Contains(withTypes, wantVitest) || !strings.Contains(withTypes, wantReact) {
		t.Fatalf("unexpected PackageJSONDeps with types: %s", withTypes)
	}
	withoutTypes := PackageJSONDeps(false, []string{"typescript"})
	wantTS := `"typescript": "` + PinnedVersions["typescript"] + `"`
	if strings.Contains(withoutTypes, "@types/node") || !strings.Contains(withoutTypes, wantTS) {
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
