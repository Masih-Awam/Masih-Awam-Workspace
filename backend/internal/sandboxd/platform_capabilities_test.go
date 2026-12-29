package sandboxd

import (
	"context"
	"errors"
	"os"
	"path/filepath"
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

func TestManagedToolchainsUnsupportedOnWindows(t *testing.T) {
	store, err := NewToolchainStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	store.currentPlatformFunc = func() (string, string) { return "windows", "amd64" }
	items, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if item.Supported || item.State != "blocked" || item.Installable || item.Repairable {
			t.Fatalf("Windows item %s must be truthfully blocked: %+v", item.Stack, item)
		}
		if !strings.Contains(strings.ToLower(item.BlockedReason+item.CompatibilityNote), "wsl2") {
			t.Fatalf("Windows item %s must explain WSL2/remote sandbox guidance: %+v", item.Stack, item)
		}
	}
	for _, stack := range []string{"nodejs", "ts-lsp", "rust-lsp", "go-lsp", "video"} {
		if _, err := store.InstallAction(context.Background(), stack, nil, "install"); err == nil || !errors.Is(err, ErrToolchainUnsupportedPlatform) {
			t.Fatalf("Windows install of %s must fail unsupported_platform, got %v", stack, err)
		}
	}
}
