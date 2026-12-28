package sandboxd

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/dependency"
)

// TestRealProvisionSmoke runs only on an explicit supported-platform smoke invocation.
// It downloads the reviewed artifacts into a disposable state directory and verifies
// activation plus the real health check.
func TestRealProvisionSmoke(t *testing.T) {
	if os.Getenv("MAWAM_REAL_SMOKE") != "1" {
		t.Skip("set MAWAM_REAL_SMOKE=1 to run real provisioning smoke on a supported platform")
	}
	stack := os.Getenv("MAWAM_SMOKE_STACK")
	if stack == "" {
		stack = "nodejs"
	}
	stateDir := os.Getenv("MAWAM_SMOKE_STATE")
	if stateDir == "" {
		dir, err := os.MkdirTemp("", "mawam-real-smoke-*")
		if err != nil {
			t.Fatal(err)
		}
		stateDir = dir
	}
	ts, err := NewToolchainStore(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	start := time.Now()
	item, err := ts.InstallAction(ctx, stack, nil, dependency.ActionInstall)
	if err != nil {
		if de := dependency.AsError(err); de != nil && de.Cause != nil {
			t.Logf("cause: %v", de.Cause)
		}
		t.Fatalf("real %s install failed: %v", stack, err)
	}
	t.Logf("installed %s version=%s healthy=%v state=%s in %s", item.Stack, item.Installed, item.Healthy, item.State, time.Since(start))
	if !item.Healthy || item.Installed == "" {
		t.Fatalf("expected healthy installed item, got %+v", item)
	}
	// Verify cached metadata after a fresh store (startup reconciliation) still reports healthy.
	reloaded, err := NewToolchainStore(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	items, err := reloaded.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		if it.Stack == stack {
			if !it.Healthy || it.State != "ready" {
				t.Fatalf("reloaded item not healthy/ready: %+v", it)
			}
			t.Logf("reloaded %s: installed=%s target=%s state=%s healthy=%v dir=%s", it.Stack, it.Installed, it.TargetVersion, it.State, it.Healthy, filepath.Join(stateDir, "toolchains", stack))
			return
		}
	}
	t.Fatalf("stack %s missing from reloaded list", stack)
}
