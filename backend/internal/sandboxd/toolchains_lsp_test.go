package sandboxd

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestRustAnalyzerPinnedChecksumFailClosed(t *testing.T) {
	ts := mustTestToolchains(t, t.TempDir())
	err := ts.installRustAnalyzerLSP(context.Background())
	if !errors.Is(err, ErrToolchainChecksum) {
		t.Fatalf("expected ErrToolchainChecksum when pinned digest missing, got: %v", err)
	}
}

func TestSanitizedLSPEnvExcludesHostSecrets(t *testing.T) {
	t.Setenv("AWS_SECRET_ACCESS_KEY", "super-secret")
	env := sanitizedLSPEnv("/tmp/lsp-work", "/usr/bin:/bin", "GOPROXY=https://proxy.golang.org,direct")
	joined := strings.Join(env, "\n")
	if strings.Contains(joined, "AWS_SECRET_ACCESS_KEY") || strings.Contains(joined, "super-secret") {
		t.Fatalf("sanitizedLSPEnv leaked host secret: %s", joined)
	}
	if !strings.Contains(joined, "LANG=C.UTF-8") || !strings.Contains(joined, "GOPROXY=https://proxy.golang.org,direct") {
		t.Fatalf("sanitizedLSPEnv missing required entries: %s", joined)
	}
}
