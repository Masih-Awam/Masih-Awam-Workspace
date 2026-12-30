package execbroker

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

func managedComponentMap(dir string, rels []string) map[string]string {
	out := map[string]string{}
	for _, rel := range rels {
		out[rel] = fileSHA256Hex(filepath.Join(dir, filepath.FromSlash(rel)))
	}
	return out
}

func TestDiscoverCapabilitiesStatusUsesMetadataWithoutProbesOrHashes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake POSIX shell toolchain scripts")
	}
	root := t.TempDir()
	t.Setenv("SANDBOX_TOOLCHAINS_DIR", root)
	t.Setenv("SANDBOX_STATE_DIR", "")
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", "")
	t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_FILE", "")
	marker := filepath.Join(t.TempDir(), "executed")
	touch := "#!/bin/sh\ntouch " + marker + "\n"
	sdkDir := filepath.Join(root, "toolchains", "go-sdk")
	writeScript(t, filepath.Join(sdkDir, "bin", "go"), touch+"if [ \"$1\" = version ]; then echo 'go version go1.27.5 linux/amd64'; fi\nif [ \"$1\" = env ]; then echo \"$GOROOT\"; fi\n")
	writeScript(t, filepath.Join(sdkDir, "bin", "gofmt"), touch+"exit 0\n")
	for _, tool := range []string{"compile", "link", "asm"} {
		writeScript(t, filepath.Join(sdkDir, "pkg", "tool", runtime.GOOS+"_"+runtime.GOARCH, tool), touch+"exit 0\n")
	}
	lspDir := filepath.Join(root, "toolchains", "go-lsp")
	writeScript(t, filepath.Join(lspDir, "bin", "gopls"), touch+"echo 'golang.org/x/tools/gopls v0.25.0'\n")
	goRels := []string{"bin/go", "bin/gofmt", "pkg/tool/" + runtime.GOOS + "_" + runtime.GOARCH + "/compile", "pkg/tool/" + runtime.GOOS + "_" + runtime.GOARCH + "/link", "pkg/tool/" + runtime.GOOS + "_" + runtime.GOARCH + "/asm"}
	writeManagedState(t, root, map[string]any{
		"go-sdk": map[string]any{"installed": "1.27.5", "components": managedComponentMap(sdkDir, goRels), "revision": "rev-go", "verified": true, "probeVersion": "1.27.5", "platformOs": runtime.GOOS, "platformArch": runtime.GOARCH},
		"go-lsp": map[string]any{"installed": "v0.25.0", "components": managedComponentMap(lspDir, []string{"bin/gopls"}), "revision": "rev-lsp", "verified": true, "probeVersion": "v0.25.0", "platformOs": runtime.GOOS, "platformArch": runtime.GOARCH, "sdkStack": "go-sdk", "sdkVersion": "1.27.5", "sdkRevision": "rev-go", "sdkIdentity": "managed:go-sdk:1.27.5:rev-go"},
	})
	start := time.Now()
	for i := 0; i < 20; i++ {
		caps := DiscoverCapabilitiesStatus()
		goProbe := caps.Toolchains["go"]
		if goProbe.Status != StatusSupported || goProbe.Trusted || goProbe.Evidence != "last_verified_metadata" || goProbe.Version != "1.27.5" {
			t.Fatalf("unexpected metadata go probe: %+v", goProbe)
		}
		gopls := caps.LSPs["gopls"]
		if gopls.Status != StatusSupported || gopls.Trusted || gopls.Evidence != "last_verified_metadata" || gopls.Version != "v0.25.0" {
			t.Fatalf("unexpected metadata gopls probe: %+v", gopls)
		}
	}
	elapsed := time.Since(start)
	t.Logf("DiscoverCapabilitiesStatus metadata-only: 20 runs in %v (avg %v)", elapsed, elapsed/20)
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("metadata capability status executed a managed toolchain binary: %v", err)
	}
	m := NewLSPManager(sourcefiles.NewService(t.TempDir(), nil), t.TempDir(), nil)
	statuses := m.Status("proj")
	m.Shutdown()
	if len(statuses) != 3 {
		t.Fatalf("expected 3 LSP statuses, got %+v", statuses)
	}
	for _, status := range statuses {
		if status.Server == "gopls" {
			if status.Version != "v0.25.0" {
				t.Fatalf("metadata LSP version mismatch: %+v", status)
			}
			if status.Status != StatusSupported && !strings.Contains(status.Reason, "strict OS sandbox unavailable") {
				t.Fatalf("metadata LSP status mismatch: %+v", status)
			}
		}
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("LSP Status executed a managed binary: %v", err)
	}
	// Full execution-admission discovery remains probe/hash based and does execute verified managed tools.
	full := DiscoverCapabilities()
	if full.Toolchains["go"].Status != StatusSupported || !full.Toolchains["go"].Trusted {
		t.Fatalf("full admission capability discovery must still verify managed Go: %+v", full.Toolchains["go"])
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("full DiscoverCapabilities admission probe did not execute verified tool: %v", err)
	}
}

func TestDiscoverCapabilitiesStatusInvalidatesOnPairingChange(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake POSIX shell toolchain scripts")
	}
	root, _, _, _ := seedManagedTrustFixture(t, "rev-old")
	writeManagedState(t, root, map[string]any{
		"go-sdk": map[string]any{"installed": "1.27.5", "components": managedComponentMap(filepath.Join(root, "toolchains", "go-sdk"), []string{"bin/go", "bin/gofmt", "pkg/tool/" + runtime.GOOS + "_" + runtime.GOARCH + "/compile", "pkg/tool/" + runtime.GOOS + "_" + runtime.GOARCH + "/link", "pkg/tool/" + runtime.GOOS + "_" + runtime.GOARCH + "/asm"}), "revision": "rev-new", "verified": true, "probeVersion": "1.27.5", "platformOs": runtime.GOOS, "platformArch": runtime.GOARCH},
		"go-lsp": map[string]any{"installed": "v0.25.0", "components": managedComponentMap(filepath.Join(root, "toolchains", "go-lsp"), []string{"bin/gopls"}), "revision": "rev-lsp", "verified": true, "probeVersion": "v0.25.0", "platformOs": runtime.GOOS, "platformArch": runtime.GOARCH, "sdkStack": "go-sdk", "sdkVersion": "1.27.5", "sdkRevision": "rev-old", "sdkIdentity": "managed:go-sdk:1.27.5:rev-old"},
	})
	caps := DiscoverCapabilitiesStatus()
	gopls := caps.LSPs["gopls"]
	if gopls.Status == StatusSupported || gopls.Trusted || !strings.Contains(gopls.Reason, "pairing changed") {
		t.Fatalf("stale persisted pairing must invalidate metadata status: %+v", gopls)
	}
}
