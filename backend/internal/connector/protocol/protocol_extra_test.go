package protocol

import (
	"errors"
	"runtime/debug"
	"strings"
	"testing"
)

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, errors.New("write error")
}

func TestModuleVersionAndWriteFailure(t *testing.T) {
	orig := readBuildInfo
	defer func() { readBuildInfo = orig }()

	// Build info unavailable
	readBuildInfo = func() (*debug.BuildInfo, bool) { return nil, false }
	if got := ModuleVersion("github.com/google/uuid"); got != "unknown" {
		t.Fatalf("expected unknown when buildinfo missing, got %q", got)
	}

	// Normal dep + replaced dep + missing dep
	readBuildInfo = func() (*debug.BuildInfo, bool) {
		return &debug.BuildInfo{
			Deps: []*debug.Module{
				{Path: "github.com/google/uuid", Version: "v1.6.0"},
				{
					Path:    "example.com/orig",
					Version: "v1.0.0",
					Replace: &debug.Module{Path: "example.com/fork", Version: "v2.3.4+incompatible"},
				},
			},
		}, true
	}
	if got := ModuleVersion("github.com/google/uuid"); got != "1.6.0" {
		t.Fatalf("expected 1.6.0, got %q", got)
	}
	if got := ModuleVersion("example.com/orig"); got != "2.3.4" {
		t.Fatalf("expected 2.3.4, got %q", got)
	}
	if got := ModuleVersion("github.com/does/not-exist"); got != "unknown" {
		t.Fatalf("expected unknown for missing module, got %q", got)
	}

	code := Run(info, &fakeTester{}, []string{"--info"}, strings.NewReader(""), failingWriter{})
	if code != 1 {
		t.Fatalf("expected exit code 1 when writer fails, got %d", code)
	}
}
