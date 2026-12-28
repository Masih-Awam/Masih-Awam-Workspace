package sandboxd

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func createFakeNodeBinaries(t *testing.T, stateDir string) {
	t.Helper()
	stackDir := filepath.Join(stateDir, "toolchains", "nodejs")
	nodeBinDir := filepath.Join(stackDir, "runtime", "bin")
	tscBinDir := filepath.Join(stackDir, "node_modules", ".bin")
	if err := os.MkdirAll(nodeBinDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(tscBinDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nodeBinDir, "node"), []byte("#!/bin/sh\necho v26.14.0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, bin := range []string{"tsc", "biome", "vitest"} {
		if err := os.WriteFile(filepath.Join(tscBinDir, bin), []byte("#!/bin/sh\necho 1.0.0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func TestToolchainStoreInstallAndUpgrade(t *testing.T) {
	stateDir := t.TempDir()
	store, err := NewToolchainStore(stateDir)
	if err != nil {
		t.Fatalf("NewToolchainStore: %v", err)
	}

	var calls int
	store.installFunc = func(_ context.Context, stack string) error {
		calls++
		if stack != "nodejs" {
			t.Fatalf("unexpected stack: %s", stack)
		}
		createFakeNodeBinaries(t, stateDir)
		return nil
	}

	ctx := context.Background()

	// 1. Fresh install ("" -> 26.14.0)
	item, err := store.Install(ctx, "nodejs")
	if err != nil {
		t.Fatalf("fresh Install: %v", err)
	}
	if calls != 1 {
		t.Fatalf("expected 1 install call, got %d", calls)
	}
	if item.Installed != nodeJSVersion {
		t.Fatalf("expected installed %s, got %q", nodeJSVersion, item.Installed)
	}

	// 2. Idempotent when installed == bundled and binaries exist on disk
	item, err = store.Install(ctx, "nodejs")
	if err != nil {
		t.Fatalf("idempotent Install: %v", err)
	}
	if calls != 1 {
		t.Fatalf("expected still 1 install call, got %d", calls)
	}
	if item.Installed != nodeJSVersion {
		t.Fatalf("expected installed %s, got %q", nodeJSVersion, item.Installed)
	}

	// 3. Upgrade when installed ("22.14.0") != bundled ("26.14.0") and binaries exist on disk
	if err := store.save(map[string]toolchainState{
		"nodejs": {Installed: "22.14.0"},
	}); err != nil {
		t.Fatalf("seed legacy state: %v", err)
	}
	item, err = store.Install(ctx, "nodejs")
	if err != nil {
		t.Fatalf("upgrade Install: %v", err)
	}
	if calls != 2 {
		t.Fatalf("expected 2 install calls after upgrade, got %d", calls)
	}
	if item.Installed != nodeJSVersion {
		t.Fatalf("expected upgraded installed %s, got %q", nodeJSVersion, item.Installed)
	}

	// Confirm state persisted on disk
	m, err := store.load()
	if err != nil {
		t.Fatalf("load state: %v", err)
	}
	if m["nodejs"].Installed != nodeJSVersion {
		t.Fatalf("expected persisted installed %s, got %q", nodeJSVersion, m["nodejs"].Installed)
	}
}

func TestToolchainStoreUsesReviewedTargetNotFloatingLookup(t *testing.T) {
	stateDir := t.TempDir()
	store, err := NewToolchainStore(stateDir)
	if err != nil {
		t.Fatalf("NewToolchainStore: %v", err)
	}
	store.lookupFunc = func(_ context.Context, stack string) (string, error) {
		if stack == "nodejs" {
			return "99.99.99", nil
		}
		return "0.0.0", nil
	}
	store.installFunc = func(_ context.Context, stack string) error {
		if stack == "nodejs" {
			createFakeNodeBinaries(t, stateDir)
		}
		return nil
	}
	ctx := context.Background()
	item, err := store.Install(ctx, "nodejs")
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	if item.Installed != nodeJSVersion || item.Bundled != nodeJSVersion || item.State != "ready" {
		t.Fatalf("expected reviewed pinned target %s, got %+v", nodeJSVersion, item)
	}
	items, err := store.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	for _, it := range items {
		if it.Stack == "nodejs" && (it.Bundled != nodeJSVersion || it.TargetVersion != nodeJSVersion || it.State != "ready") {
			t.Fatalf("reviewed target diverged: %+v", it)
		}
	}
}
