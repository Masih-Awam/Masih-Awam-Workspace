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
	items, lErr := ts.List()
	if lErr != nil {
		t.Fatal(lErr)
	}
	for _, it := range items {
		if it.Stack == "rust-lsp" {
			if it.Supported {
				t.Fatalf("expected rust-lsp Supported=false when checksum is unprovisioned")
			}
		}
		if (it.Stack == "go-lsp" || it.Stack == "ts-lsp") && it.Installed == "" && it.Supported {
			t.Fatalf("expected %s Supported=false when isolated checksum-verified provisioning is unconfigured", it.Stack)
		}
	}
}

func TestGoplsAndTypeScriptLSPFailClosedWithoutHostFallback(t *testing.T) {
	ts := mustTestToolchains(t, t.TempDir())
	if err := ts.installGoplsLSP(context.Background()); !errors.Is(err, ErrToolchainChecksum) {
		t.Fatalf("expected ErrToolchainChecksum for go-lsp, got: %v", err)
	}
	if err := ts.installTypeScriptLSP(context.Background()); !errors.Is(err, ErrToolchainChecksum) {
		t.Fatalf("expected ErrToolchainChecksum for ts-lsp when locked manifest missing, got: %v", err)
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
