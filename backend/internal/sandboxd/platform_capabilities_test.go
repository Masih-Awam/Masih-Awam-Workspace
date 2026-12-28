package sandboxd

import (
	"context"
	"errors"
	"strings"
	"testing"
)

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
