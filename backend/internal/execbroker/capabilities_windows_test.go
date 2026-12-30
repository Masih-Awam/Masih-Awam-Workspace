//go:build windows

package execbroker

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWindowsManagedToolchainCandidatesUseNodePrefix(t *testing.T) {
	state := t.TempDir()
	t.Setenv("SANDBOX_STATE_DIR", state)
	t.Setenv("SANDBOX_TOOLCHAINS_DIR", "")
	runtimeDir := filepath.Join(state, "toolchains", "nodejs", "runtime")
	mustWrite := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	nodeExe := filepath.Join(runtimeDir, "bin", "node.exe")
	npmCLI := filepath.Join(runtimeDir, "node_modules", "npm", "bin", "npm-cli.js")
	mustWrite(nodeExe, "node")
	mustWrite(npmCLI, "npm")
	tscJS := filepath.Join(state, "toolchains", "nodejs", "node_modules", "typescript", "bin", "tsc")
	mustWrite(tscJS, "tsc")
	tsLSP := filepath.Join(state, "toolchains", "ts-lsp")
	tslspCLI := filepath.Join(tsLSP, "node_modules", "typescript-language-server", "lib", "cli.mjs")
	mustWrite(tslspCLI, "lsp")
	mustWrite(filepath.Join(state, "toolchains", "rust-lsp", "bin", "rust-analyzer.exe"), "ra")
	mustWrite(filepath.Join(state, "toolchains", "go-lsp", "bin", "gopls.exe"), "gopls")

	contains := func(name, wantPath string, wantPrefix ...string) bool {
		for _, cand := range managedToolchainCandidates(name) {
			if !strings.EqualFold(cand.path, wantPath) {
				continue
			}
			if len(wantPrefix) == 0 && len(cand.prefix) == 0 {
				return true
			}
			if strings.Join(cand.prefix, "|") == strings.Join(wantPrefix, "|") {
				return true
			}
		}
		return false
	}
	if !contains("npm", nodeExe, npmCLI) {
		t.Fatalf("npm candidate must invoke node.exe with npm-cli.js: %+v", managedToolchainCandidates("npm"))
	}
	if !contains("tsc", nodeExe, tscJS) {
		t.Fatalf("tsc candidate must invoke node.exe with typescript bin/tsc: %+v", managedToolchainCandidates("tsc"))
	}
	if !contains("typescript-language-server", nodeExe, tslspCLI) {
		t.Fatalf("typescript-language-server candidate must invoke node.exe with cli.mjs: %+v", managedToolchainCandidates("typescript-language-server"))
	}
	if !contains("rust-analyzer", filepath.Join(state, "toolchains", "rust-lsp", "bin", "rust-analyzer.exe")) {
		t.Fatalf("rust-analyzer candidate missing: %+v", managedToolchainCandidates("rust-analyzer"))
	}
	if !contains("gopls", filepath.Join(state, "toolchains", "go-lsp", "bin", "gopls.exe")) {
		t.Fatalf("gopls candidate missing: %+v", managedToolchainCandidates("gopls"))
	}
}

func TestWindowsPathTrustAndRootCaseHandling(t *testing.T) {
	base := t.TempDir()
	child := filepath.Join(base, "dir", "binary.exe")
	if err := os.MkdirAll(filepath.Dir(child), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(child, []byte("bin"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !isWithinAnyRoot(child, []string{strings.ToUpper(base)}) {
		t.Fatalf("Windows root containment must be case-insensitive")
	}
	if isWithinAnyRoot(filepath.Join(base, "other", "binary.exe"), []string{base}) {
		t.Fatalf("unrelated sibling must not be within root")
	}
	if _, err := validateApprovedRoot(`C:\`); err == nil {
		t.Fatalf("drive root must be rejected as an approved root")
	}
	sshDir := filepath.Join(base, ".ssh")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := validateApprovedRoot(sshDir); err == nil {
		t.Fatalf("credential directory .ssh must be rejected")
	}
}

func TestWindowsProbeCandidatePrefixExecutesAndIsRecorded(t *testing.T) {
	cmdExe := filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")
	if _, err := os.Stat(cmdExe); err != nil {
		t.Skipf("cmd.exe unavailable: %v", err)
	}
	probe := probeBinaryCandidates("version-probe", "test", "toolchain", []probeCandidate{{
		path:   cmdExe,
		prefix: []string{"/c", "echo 1.2.3"},
	}}, "")
	if probe.Status != StatusSupported || probe.Version != "1.2.3" {
		t.Fatalf("prefixed probe failed: %+v", probe)
	}
	if len(probe.BinaryArgs) != 2 || probe.BinaryArgs[0] != "/c" || probe.BinaryArgs[1] != "echo 1.2.3" {
		t.Fatalf("BinaryArgs not recorded: %+v", probe.BinaryArgs)
	}
}
