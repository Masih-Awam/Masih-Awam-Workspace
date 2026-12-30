package execbroker

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func writeManagedState(t *testing.T, root string, states map[string]any) {
	t.Helper()
	raw, err := json.MarshalIndent(states, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "toolchains.json"), raw, 0o640); err != nil {
		t.Fatal(err)
	}
}

func writeScript(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestManagedSDKProbesAreTrustedAndChosenOverHost(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake POSIX shell toolchain scripts")
	}
	root := t.TempDir()
	t.Setenv("SANDBOX_TOOLCHAINS_DIR", root)
	t.Setenv("SANDBOX_STATE_DIR", "")
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", "")
	t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_FILE", "")

	sdkDir := filepath.Join(root, "toolchains", "go-sdk")
	writeScript(t, filepath.Join(sdkDir, "bin", "go"), "#!/bin/sh\necho 'go version go1.27.5 linux/amd64'\n")
	writeScript(t, filepath.Join(sdkDir, "bin", "gofmt"), "#!/bin/sh\nexit 0\n")
	lspDir := filepath.Join(root, "toolchains", "go-lsp")
	writeScript(t, filepath.Join(lspDir, "bin", "gopls"), "#!/bin/sh\necho 'golang.org/x/tools/gopls v0.25.0'\n")
	rsDir := filepath.Join(root, "toolchains", "rust-sdk")
	writeScript(t, filepath.Join(rsDir, "bin", "rustc"), "#!/bin/sh\necho 'rustc 1.101.0 (4fe83d837 2026-12-22)'\n")
	writeScript(t, filepath.Join(rsDir, "bin", "cargo"), "#!/bin/sh\necho 'cargo 1.101.0 (6b5fa4792 2026-12-16)'\n")
	writeManagedState(t, root, map[string]any{
		"go-sdk":   map[string]any{"installed": "1.27.5", "verified": true, "probeVersion": "1.27.5", "platformOs": runtime.GOOS, "platformArch": runtime.GOARCH},
		"go-lsp":   map[string]any{"installed": "v0.25.0", "verified": true, "probeVersion": "v0.25.0", "platformOs": runtime.GOOS, "platformArch": runtime.GOARCH, "sdkStack": "go-sdk", "sdkVersion": "1.27.5"},
		"rust-sdk": map[string]any{"installed": "1.101.0", "verified": true, "probeVersion": "1.101.0", "platformOs": runtime.GOOS, "platformArch": runtime.GOARCH},
	})

	// Put a decoy host binary first in PATH; managed resolution must win from state.
	hostDir := t.TempDir()
	writeScript(t, filepath.Join(hostDir, "go"), "#!/bin/sh\necho 'go version go1.20.0 host'\n")
	t.Setenv("PATH", hostDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	caps := DiscoverCapabilities()
	goProbe := caps.Toolchains["go"]
	if goProbe.Status != StatusSupported || !goProbe.Trusted || goProbe.ProvisionSource != "managed" {
		t.Fatalf("managed Go SDK not selected as trusted: %+v", goProbe)
	}
	if !strings.Contains(goProbe.BinaryPath, filepath.Join("toolchains", "go-sdk")) || strings.Contains(goProbe.BinaryPath, hostDir) {
		t.Fatalf("managed Go probe used wrong binary: %s", goProbe.BinaryPath)
	}
	if !strings.Contains(goProbe.Version, "1.27.5") {
		t.Fatalf("unexpected managed Go version output: %q", goProbe.Version)
	}
	envJoined := strings.Join(goProbe.Env, "\n")
	if !strings.Contains(envJoined, "GOROOT="+filepath.Join(root, "toolchains", "go-sdk")) || !strings.Contains(strings.Join(goProbe.BinDirs, "\n"), filepath.Join(root, "toolchains", "go-sdk", "bin")) {
		t.Fatalf("managed Go probe missing GOROOT/bin dirs: env=%v bin=%v", goProbe.Env, goProbe.BinDirs)
	}
	gopls := caps.LSPs["gopls"]
	if gopls.Status != StatusSupported || !gopls.Trusted || gopls.ProvisionSource != "managed" {
		t.Fatalf("managed gopls not trusted: %+v", gopls)
	}
	if !strings.Contains(strings.Join(gopls.ReadOnlyPaths, "\n"), filepath.Join(root, "toolchains", "go-sdk")) {
		t.Fatalf("managed gopls missing Go SDK read path: %+v", gopls.ReadOnlyPaths)
	}
	rustc := caps.Toolchains["rustc"]
	if rustc.Status != StatusSupported || !rustc.Trusted || rustc.ProvisionSource != "managed" || !strings.Contains(rustc.Version, "1.101.0") {
		t.Fatalf("managed rustc not trusted: %+v", rustc)
	}
	if !strings.Contains(strings.Join(rustc.Env, "\n"), "RUST_SRC_PATH="+filepath.Join(rsDir, "lib", "rustlib", "src", "rust", "library")) {
		t.Fatalf("managed rustc missing RUST_SRC_PATH: %v", rustc.Env)
	}
	// Environment used to invoke tools merges managed probe env and bin dirs.
	env := buildSanitizedToolEnv(goProbe, t.TempDir(), t.TempDir(), t.TempDir(), 256)
	if !strings.Contains(strings.Join(env, "\n"), "GOROOT="+filepath.Join(root, "toolchains", "go-sdk")) {
		t.Fatalf("buildSanitizedToolEnv dropped managed env: %v", env)
	}
	pathEntry := ""
	for _, e := range env {
		if strings.HasPrefix(e, "PATH=") {
			pathEntry = e
		}
	}
	if !strings.Contains(pathEntry, filepath.Join(root, "toolchains", "go-sdk", "bin")) {
		t.Fatalf("buildSanitizedToolEnv PATH missing managed bin dir: %q", pathEntry)
	}
}

func TestManagedProbeBlockedWhenRecordedButUnhealthyDoesNotFallback(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake POSIX shell toolchain scripts")
	}
	root := t.TempDir()
	t.Setenv("SANDBOX_TOOLCHAINS_DIR", root)
	t.Setenv("SANDBOX_STATE_DIR", "")
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", "")
	t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_FILE", "")
	writeManagedState(t, root, map[string]any{
		"go-sdk": map[string]any{"installed": "1.27.5", "verified": false, "probeVersion": "1.27.5", "platformOs": runtime.GOOS, "platformArch": runtime.GOARCH},
	})
	caps := DiscoverCapabilities()
	goProbe := caps.Toolchains["go"]
	if goProbe.Trusted || goProbe.ProvisionSource == "managed" && goProbe.Status == StatusSupported {
		t.Fatalf("unverified managed state must not be trusted: %+v", goProbe)
	}
}
