package governance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCountPhysicalLinesBoundaries(t *testing.T) {
	if got := CountPhysicalLines(nil); got != 0 {
		t.Fatalf("empty bytes = %d, want 0", got)
	}
	if got := CountPhysicalLines([]byte("single line no newline")); got != 1 {
		t.Fatalf("single line without newline = %d, want 1", got)
	}
	if got := CountPhysicalLines([]byte("a\r\nb\r\n")); got != 2 {
		t.Fatalf("CRLF 2 lines = %d, want 2", got)
	}
	if got := CountPhysicalLines([]byte("// comment\n\nfunc x() {}\n")); got != 3 {
		t.Fatalf("comment + blank + code = %d, want 3", got)
	}

	makeLines := func(n int, sep string, trailing bool) []byte {
		var b strings.Builder
		for i := 0; i < n; i++ {
			if i == n-1 && !trailing {
				b.WriteString("const last = 1;")
			} else if i%3 == 0 {
				b.WriteString("// comment")
			} else if i%5 == 0 {
				// blank line
			} else {
				b.WriteString("const x = 1;")
			}
			if i < n-1 || trailing {
				b.WriteString(sep)
			}
		}
		return []byte(b.String())
	}

	if got := CountPhysicalLines(makeLines(799, "\n", true)); got != 799 {
		t.Fatalf("799 LF = %d", got)
	}
	if got := CountPhysicalLines(makeLines(800, "\n", true)); got != 800 {
		t.Fatalf("800 LF = %d", got)
	}
	if got := CountPhysicalLines(makeLines(801, "\n", false)); got != 801 {
		t.Fatalf("801 LF no trailing = %d", got)
	}
	if got := CountPhysicalLines(makeLines(801, "\r\n", true)); got != 801 {
		t.Fatalf("801 CRLF = %d", got)
	}
}

func TestCheckFilesLineLimitsAndExclusions(t *testing.T) {
	lines800 := []byte(strings.Repeat("// ok\n", 800))
	lines801 := []byte(strings.Repeat("// too long\n", 801))

	files := map[string][]byte{
		"src/ok.ts":                 lines800,
		"src/generated/App.tsx":     lines801, // generated source is NOT exempt
		"backend/main_test.go":      lines801,
		"package-lock.json":         lines801, // lockfile excluded
		"go.sum":                    lines801, // lockfile excluded
		"node_modules/pkg/index.js": lines801, // vendor dir excluded
		"assets/logo.png":           lines801, // binary asset excluded
	}

	violations := CheckFilesLineLimits(files)
	if len(violations) != 2 {
		t.Fatalf("expected 2 violations, got %d: %+v", len(violations), violations)
	}
	if violations[0].Path != "backend/main_test.go" || violations[0].Lines != 801 {
		t.Fatalf("unexpected violation[0]: %+v", violations[0])
	}
	if violations[1].Path != "src/generated/App.tsx" || violations[1].Lines != 801 {
		t.Fatalf("unexpected violation[1]: %+v", violations[1])
	}
	if msg := FormatLineViolations(violations); !strings.Contains(msg, "801 > 800") {
		t.Fatalf("unexpected formatted message: %q", msg)
	}
}

func TestCheckDirLineLimits(t *testing.T) {
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "node_modules", "dep"), 0o750)
	_ = os.MkdirAll(filepath.Join(dir, "src"), 0o750)
	_ = os.WriteFile(filepath.Join(dir, "node_modules", "dep", "big.js"), []byte(strings.Repeat("x\n", 900)), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "src", "ok.go"), []byte(strings.Repeat("package a\n", 800)), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "src", "bad.go"), []byte(strings.Repeat("package a\n", 801)), 0o600)

	violations, err := CheckDirLineLimits(dir)
	if err != nil {
		t.Fatalf("CheckDirLineLimits: %v", err)
	}
	if len(violations) != 1 || violations[0].Path != "src/bad.go" {
		t.Fatalf("expected only src/bad.go violation, got %+v", violations)
	}

	// Config files and generated files are included; lockfiles/assets excluded.
	for _, p := range []string{"tsconfig.json", "biome.json", "package.json", "Makefile", "Dockerfile", ".github/workflows/ci.yml"} {
		if !IsApplicableSourcePath(p) {
			t.Fatalf("expected %q to be applicable", p)
		}
	}
	for _, p := range []string{"package-lock.json", "go.sum", "Cargo.lock", "yarn.lock", "pnpm-lock.yaml", "assets/img.png"} {
		if IsApplicableSourcePath(p) {
			t.Fatalf("expected %q to be excluded", p)
		}
	}
}
