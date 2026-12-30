package sandboxd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func r74SeedStackDir(t *testing.T, dir, marker, version, revision string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, bin := range []string{"gopls", "rust-analyzer"} {
		if err := os.WriteFile(filepath.Join(dir, "bin", bin), []byte("#!/bin/sh\n# "+marker+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "marker.txt"), []byte(marker), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeRevisionMetaAtomic(dir, version, nil, revision, true, version, "2026-12-28T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
}

func r74WriteToolchainState(t *testing.T, stateDir string, st map[string]toolchainState) {
	t.Helper()
	for stack, state := range st {
		if isManagedTrustStack(stack) && state.Components == nil {
			dir := stateDir
			if dir != "" {
				dir = filepath.Join(stateDir, "toolchains", stack)
			}
			if dir != "" {
				if comps, err := computeComponentDigests(stack, dir, runtime.GOOS, runtime.GOARCH); err == nil {
					state.Components = comps
				}
			}
		}
		st[stack] = state
	}
	for _, lsp := range []string{"go-lsp", "rust-lsp"} {
		state, ok := st[lsp]
		if !ok || state.Installed == "" || state.SDKIdentity != "" {
			continue
		}
		var sdkStack string
		if lsp == "go-lsp" {
			sdkStack = "go-sdk"
		} else {
			sdkStack = "rust-sdk"
		}
		if sdk, ok := st[sdkStack]; ok && sdk.Installed != "" && sdk.Revision != "" {
			managedLSPBinding(sdkStack, sdk.Installed, sdk.Revision).applyTo(&state)
			st[lsp] = state
		}
	}
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, "toolchains.json"), raw, 0o640); err != nil {
		t.Fatal(err)
	}
}
