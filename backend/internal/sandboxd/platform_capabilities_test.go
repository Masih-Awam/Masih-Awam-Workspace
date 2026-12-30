package sandboxd

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestIsExecutableFileInfo(t *testing.T) {
	dir := t.TempDir()
	nonExec := filepath.Join(dir, "mawam.exe")
	if err := os.WriteFile(nonExec, []byte("stub"), 0o644); err != nil {
		t.Fatal(err)
	}
	nonExecInfo, err := os.Stat(nonExec)
	if err != nil {
		t.Fatal(err)
	}
	execFile := filepath.Join(dir, "mawam")
	if err := os.WriteFile(execFile, []byte("stub"), 0o755); err != nil {
		t.Fatal(err)
	}
	execInfo, err := os.Stat(execFile)
	if err != nil {
		t.Fatal(err)
	}
	dirInfo, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if isExecutableFileInfo(nil, "windows") || isExecutableFileInfo(nil, "linux") {
		t.Fatal("nil FileInfo must not be executable")
	}
	if isExecutableFileInfo(dirInfo, "windows") || isExecutableFileInfo(dirInfo, "linux") {
		t.Fatal("directory must not be executable")
	}
	if !isExecutableFileInfo(nonExecInfo, "windows") {
		t.Fatal("regular 0o644 file must be accepted on windows where os.Stat omits 0o111 bits")
	}
	if isExecutableFileInfo(nonExecInfo, "linux") || isExecutableFileInfo(nonExecInfo, "darwin") {
		t.Fatal("non-executable 0o644 file must be rejected on unix")
	}
	if !isExecutableFileInfo(execInfo, "linux") || !isExecutableFileInfo(execInfo, "darwin") || !isExecutableFileInfo(execInfo, "windows") {
		t.Fatal("executable regular file must be accepted on all platforms")
	}
}

func TestManagedToolchainsWindowsCapabilities(t *testing.T) {
	if runtime.GOOS == "windows" {
		if caps := DetectCapabilities(); !caps.StrictReady() {
			if !caps.SetupRequired || !strings.Contains(caps.BlockedReason, "sandbox-setup") {
				t.Fatalf("unprovisioned Windows host must fail closed with setup guidance: %+v", caps)
			}
			return
		}
	}
	if ok, note := platformSupportFor("nodejs", "windows", "amd64"); !ok {
		t.Fatalf("windows/amd64 must be supported: %s", note)
	}
	if ok, note := platformSupportFor("nodejs", "windows", "arm64"); ok || !strings.Contains(note, "amd64") {
		t.Fatalf("windows/arm64 must be unsupported with arch guidance: %v %q", ok, note)
	}
	store, err := NewToolchainStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	store.currentPlatformFunc = func() (string, string) { return "windows", "amd64" }
	for _, stack := range []string{"nodejs", "ts-lsp", "video", "go-sdk", "go-lsp"} {
		if supported, note := store.capabilityFor(stack, "windows", "amd64"); !supported {
			t.Fatalf("Windows capability %s must be supported on amd64: %s", stack, note)
		}
	}
	// Rust SDK/LSP on Windows AMD64 use the reviewed MSVC target and require an MSVC linker.
	store.rustLinkerFunc = func(goos, goarch string) (string, error) {
		return `C:\Program Files\Microsoft Visual Studio\2022\BuildTools\VC\Tools\MSVC\14.40\bin\Hostx64\x64\link.exe`, nil
	}
	for _, stack := range []string{"rust-sdk", "rust-lsp"} {
		if supported, note := store.capabilityFor(stack, "windows", "amd64"); !supported {
			t.Fatalf("Windows capability %s with MSVC linker must be supported on amd64: %s", stack, note)
		}
	}
	store.rustLinkerFunc = func(goos, goarch string) (string, error) {
		return "", fmt.Errorf("%w: Visual Studio Build Tools MSVC linker not found", ErrMissingPrerequisite)
	}
	for _, stack := range []string{"rust-sdk", "rust-lsp"} {
		supported, note := store.capabilityFor(stack, "windows", "amd64")
		if supported || !strings.Contains(strings.ToLower(note), "linker") {
			t.Fatalf("Windows %s without MSVC linker must fail closed with actionable linker guidance: %v %q", stack, supported, note)
		}
	}
	for _, stack := range []string{"nodejs", "ts-lsp", "rust-lsp", "video"} {
		if _, err := nodeArchivePinForStack(stack); err != nil && strings.Contains(err.Error(), "not") {
			t.Fatalf("unexpected stack %s: %v", stack, err)
		}
	}
}

// nodeArchivePinForStack is a small test helper that verifies Windows archive/pin availability.
func nodeArchivePinForStack(stack string) (string, error) {
	switch stack {
	case "nodejs":
		pin, err := nodeArchivePin("windows", "amd64", "zip")
		return pin.SHA256, err
	case "rust-lsp":
		asset, err := rustAnalyzerAsset("windows", "amd64")
		return asset.SHA256, err
	case "video":
		pin, err := chromeHeadlessShellPin("windows", "amd64")
		if err != nil {
			return "", err
		}
		if _, err := videoCompositorPackage("windows", "amd64"); err != nil {
			return "", err
		}
		return pin.SHA256, nil
	case "ts-lsp":
		if len(tsLSPPackageJSON) == 0 || len(tsLSPPackageLock) == 0 {
			return "", fmt.Errorf("missing ts-lsp manifest")
		}
		return "manifest", nil
	}
	return "", fmt.Errorf("unknown stack %s", stack)
}
