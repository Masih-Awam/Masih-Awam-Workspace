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
	for _, tool := range []string{"compile", "link", "asm"} {
		writeScript(t, filepath.Join(sdkDir, "pkg", "tool", runtime.GOOS+"_"+runtime.GOARCH, tool), "#!/bin/sh\nexit 0\n")
	}
	lspDir := filepath.Join(root, "toolchains", "go-lsp")
	writeScript(t, filepath.Join(lspDir, "bin", "gopls"), "#!/bin/sh\necho 'golang.org/x/tools/gopls v0.25.0'\n")
	rsDir := filepath.Join(root, "toolchains", "rust-sdk")
	writeScript(t, filepath.Join(rsDir, "bin", "rustc"), "#!/bin/sh\necho 'rustc 1.101.0 (4fe83d837 2026-12-22)'\n")
	writeScript(t, filepath.Join(rsDir, "bin", "cargo"), "#!/bin/sh\necho 'cargo 1.101.0 (6b5fa4792 2026-12-16)'\n")
	for _, tool := range []string{"rustfmt", "clippy-driver", "cargo-clippy"} {
		writeScript(t, filepath.Join(rsDir, "bin", tool), "#!/bin/sh\nexit 0\n")
	}
	goComponents := map[string]string{}
	for _, rel := range []string{"bin/go", "bin/gofmt", "pkg/tool/" + runtime.GOOS + "_" + runtime.GOARCH + "/compile", "pkg/tool/" + runtime.GOOS + "_" + runtime.GOARCH + "/link", "pkg/tool/" + runtime.GOOS + "_" + runtime.GOARCH + "/asm"} {
		goComponents[rel] = fileSHA256Hex(filepath.Join(sdkDir, filepath.FromSlash(rel)))
	}
	rustComponents := map[string]string{}
	for _, rel := range []string{"bin/rustc", "bin/cargo", "bin/rustfmt", "bin/clippy-driver", "bin/cargo-clippy"} {
		rustComponents[rel] = fileSHA256Hex(filepath.Join(rsDir, filepath.FromSlash(rel)))
	}
	lspComponents := map[string]string{"bin/gopls": fileSHA256Hex(filepath.Join(lspDir, "bin", "gopls"))}
	writeManagedState(t, root, map[string]any{
		"go-sdk":   map[string]any{"installed": "1.27.5", "components": goComponents, "revision": "rev-go", "verified": true, "probeVersion": "1.27.5", "platformOs": runtime.GOOS, "platformArch": runtime.GOARCH},
		"go-lsp":   map[string]any{"installed": "v0.25.0", "components": lspComponents, "revision": "rev-go-lsp", "verified": true, "probeVersion": "v0.25.0", "platformOs": runtime.GOOS, "platformArch": runtime.GOARCH, "sdkStack": "go-sdk", "sdkVersion": "1.27.5", "sdkRevision": "rev-go", "sdkIdentity": "managed:go-sdk:1.27.5:rev-go"},
		"rust-sdk": map[string]any{"installed": "1.101.0", "components": rustComponents, "revision": "rev-rust", "verified": true, "probeVersion": "1.101.0", "platformOs": runtime.GOOS, "platformArch": runtime.GOARCH},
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

func seedManagedTrustFixture(t *testing.T, lspSDKRevision string) (root, sdkDir, lspDir, rsDir string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake POSIX shell toolchain scripts")
	}
	root = t.TempDir()
	t.Setenv("SANDBOX_TOOLCHAINS_DIR", root)
	t.Setenv("SANDBOX_STATE_DIR", "")
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", "")
	t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_FILE", "")
	t.Setenv("MAWAM_REQUIRE_TRUSTED_TOOLCHAINS", "")
	sdkDir = filepath.Join(root, "toolchains", "go-sdk")
	writeScript(t, filepath.Join(sdkDir, "bin", "go"), "#!/bin/sh\necho 'go version go1.27.5 linux/amd64'\n")
	writeScript(t, filepath.Join(sdkDir, "bin", "gofmt"), "#!/bin/sh\nexit 0\n")
	for _, tool := range []string{"compile", "link", "asm"} {
		writeScript(t, filepath.Join(sdkDir, "pkg", "tool", runtime.GOOS+"_"+runtime.GOARCH, tool), "#!/bin/sh\nexit 0\n")
	}
	lspDir = filepath.Join(root, "toolchains", "go-lsp")
	writeScript(t, filepath.Join(lspDir, "bin", "gopls"), "#!/bin/sh\necho 'golang.org/x/tools/gopls v0.25.0'\n")
	rsDir = filepath.Join(root, "toolchains", "rust-sdk")
	writeScript(t, filepath.Join(rsDir, "bin", "rustc"), "#!/bin/sh\necho 'rustc 1.101.0 (4fe83d837 2026-12-22)'\n")
	writeScript(t, filepath.Join(rsDir, "bin", "cargo"), "#!/bin/sh\necho 'cargo 1.101.0 (6b5fa4792 2026-12-16)'\n")
	for _, tool := range []string{"rustfmt", "clippy-driver", "cargo-clippy"} {
		writeScript(t, filepath.Join(rsDir, "bin", tool), "#!/bin/sh\nexit 0\n")
	}
	goComponents := map[string]string{}
	for _, rel := range []string{"bin/go", "bin/gofmt", "pkg/tool/" + runtime.GOOS + "_" + runtime.GOARCH + "/compile", "pkg/tool/" + runtime.GOOS + "_" + runtime.GOARCH + "/link", "pkg/tool/" + runtime.GOOS + "_" + runtime.GOARCH + "/asm"} {
		goComponents[rel] = fileSHA256Hex(filepath.Join(sdkDir, filepath.FromSlash(rel)))
	}
	rustComponents := map[string]string{}
	for _, rel := range []string{"bin/rustc", "bin/cargo", "bin/rustfmt", "bin/clippy-driver", "bin/cargo-clippy"} {
		rustComponents[rel] = fileSHA256Hex(filepath.Join(rsDir, filepath.FromSlash(rel)))
	}
	lspComponents := map[string]string{"bin/gopls": fileSHA256Hex(filepath.Join(lspDir, "bin", "gopls"))}
	writeManagedState(t, root, map[string]any{
		"go-sdk":   map[string]any{"installed": "1.27.5", "components": goComponents, "revision": "rev-go", "verified": true, "probeVersion": "1.27.5", "platformOs": runtime.GOOS, "platformArch": runtime.GOARCH},
		"go-lsp":   map[string]any{"installed": "v0.25.0", "components": lspComponents, "revision": "rev-go-lsp", "verified": true, "probeVersion": "v0.25.0", "platformOs": runtime.GOOS, "platformArch": runtime.GOARCH, "sdkStack": "go-sdk", "sdkVersion": "1.27.5", "sdkRevision": lspSDKRevision, "sdkIdentity": "managed:go-sdk:1.27.5:" + lspSDKRevision},
		"rust-sdk": map[string]any{"installed": "1.101.0", "components": rustComponents, "revision": "rev-rust", "verified": true, "probeVersion": "1.101.0", "platformOs": runtime.GOOS, "platformArch": runtime.GOARCH},
	})
	return root, sdkDir, lspDir, rsDir
}

func TestManagedProbeRejectsTamperedAndSymlinkedExecutables(t *testing.T) {
	for _, mode := range []string{"tamper", "symlink"} {
		t.Run(mode, func(t *testing.T) {
			_, sdkDir, lspDir, rsDir := seedManagedTrustFixture(t, "rev-go")
			goBin := filepath.Join(sdkDir, "bin", "go")
			if mode == "tamper" {
				writeScript(t, goBin, "#!/bin/sh\necho 'go version go1.27.5 tampered'\n")
				writeScript(t, filepath.Join(rsDir, "bin", "rustc"), "#!/bin/sh\necho tampered\n")
				writeScript(t, filepath.Join(lspDir, "bin", "gopls"), "#!/bin/sh\necho tampered-gopls\n")
			} else {
				target := filepath.Join(t.TempDir(), "go-copy")
				writeScript(t, target, "#!/bin/sh\necho 'go version go1.27.5 linux/amd64'\n")
				if err := os.Remove(goBin); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(target, goBin); err != nil {
					t.Skipf("symlink unsupported: %v", err)
				}
			}
			caps := DiscoverCapabilities()
			if mode == "tamper" {
				for _, probe := range []struct {
					name string
					got  ToolProbe
				}{
					{"go", caps.Toolchains["go"]},
					{"rustc", caps.Toolchains["rustc"]},
					{"cargo", caps.Toolchains["cargo"]},
					{"gopls", caps.LSPs["gopls"]},
				} {
					if probe.got.Trusted || probe.got.Status == StatusSupported || !strings.Contains(probe.got.ProvisionSource, "managed") {
						t.Fatalf("tampered %s must be blocked before probe execution: %+v", probe.name, probe.got)
					}
				}
			} else {
				goProbe := caps.Toolchains["go"]
				gopls := caps.LSPs["gopls"]
				if goProbe.Trusted || goProbe.Status == StatusSupported || gopls.Trusted || gopls.Status == StatusSupported {
					t.Fatalf("symlinked managed component must be rejected: go=%+v gopls=%+v", goProbe, gopls)
				}
			}
		})
	}
}

func TestManagedLSPRejectsPairMismatchAndMissingSDKWithoutHostFallback(t *testing.T) {
	t.Run("mismatched-pair", func(t *testing.T) {
		seedManagedTrustFixture(t, "rev-stale")
		caps := DiscoverCapabilities()
		gopls := caps.LSPs["gopls"]
		if gopls.Trusted || gopls.Status == StatusSupported || !strings.Contains(gopls.Reason, "pairing") {
			t.Fatalf("mismatched SDK/LSP pair must be blocked before probe: %+v", gopls)
		}
	})
	t.Run("missing-sdk", func(t *testing.T) {
		root, sdkDir, _, _ := seedManagedTrustFixture(t, "rev-go")
		if err := os.RemoveAll(sdkDir); err != nil {
			t.Fatal(err)
		}
		rawState, err := os.ReadFile(filepath.Join(root, "toolchains.json"))
		if err != nil {
			t.Fatal(err)
		}
		var states map[string]any
		if err := json.Unmarshal(rawState, &states); err != nil {
			t.Fatal(err)
		}
		delete(states, "go-sdk")
		writeManagedState(t, root, states)
		hostDir := t.TempDir()
		writeScript(t, filepath.Join(hostDir, "go"), "#!/bin/sh\necho 'go version go1.27.5 host'\n")
		t.Setenv("PATH", hostDir+string(os.PathListSeparator)+os.Getenv("PATH"))
		caps := DiscoverCapabilities()
		gopls := caps.LSPs["gopls"]
		if gopls.Trusted || gopls.Status == StatusSupported {
			t.Fatalf("missing managed SDK must block gopls without host fallback: %+v", gopls)
		}
		if strings.Contains(gopls.BinaryPath, hostDir) {
			t.Fatalf("gopls fell back to host binary: %+v", gopls)
		}
	})
}

func TestManagedToolchainPinsTakePrecedenceAndInvalidPinsFailClosed(t *testing.T) {
	seedManagedTrustFixture(t, "rev-go")
	hostDir := t.TempDir()
	pinnedBin := filepath.Join(hostDir, "go")
	writeScript(t, pinnedBin, "#!/bin/sh\necho 'go version go1.26.0 pinned'\n")
	pin := map[string]any{
		"go": map[string]any{
			"binaryPath":      pinnedBin,
			"expectedSha256":  fileSHA256Hex(pinnedBin),
			"expectedVersion": "go version go1.26.0",
			"approvedRoots":   []string{hostDir},
		},
	}
	raw, err := json.Marshal(pin)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", string(raw))
	caps := DiscoverCapabilities()
	goProbe := caps.Toolchains["go"]
	if goProbe.ProvisionSource != "owner_pinned" || !goProbe.Trusted || goProbe.Status != StatusSupported || !strings.Contains(goProbe.Version, "1.26.0") || goProbe.BinaryPath != pinnedBin {
		t.Fatalf("explicit owner pin must win over managed toolchain: %+v", goProbe)
	}
	if strings.Contains(goProbe.BinaryPath, "toolchains") {
		t.Fatalf("managed binary bypassed explicit pin: %+v", goProbe)
	}
	// Invalid pin configuration must fail closed even when healthy managed state exists.
	t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", "{")
	caps = DiscoverCapabilities()
	goProbe = caps.Toolchains["go"]
	if goProbe.Trusted || goProbe.Status == StatusSupported || !strings.Contains(goProbe.Reason, "pins") && !strings.Contains(goProbe.Reason, "JSON") {
		t.Fatalf("invalid pin config must block managed fallback: %+v", goProbe)
	}
}
