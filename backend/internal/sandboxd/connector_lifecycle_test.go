package sandboxd

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/dependency"
)

func writeTestConnectorScript(t *testing.T, path, version string) string {
	t.Helper()
	content := "#!/bin/sh\n" +
		"if [ \"$1\" = \"--info\" ] || [ \"$3\" = \"--info\" ]; then\n" +
		"  echo '{\"engine\":\"sqlite\",\"name\":\"SQLite\",\"driver\":\"fakedriver\",\"version\":\"" + version + "\"}'\n" +
		"  exit 0\n" +
		"fi\n" +
		"cat >/dev/null\n" +
		"echo '{\"test\":{\"ok\":true,\"message\":\"Connected.\"}}'\n"
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	return content
}

func TestCleanConnectorLifecycleCorruptStateAndRepair(t *testing.T) {
	bundle, state := t.TempDir(), t.TempDir()
	writeTestConnectorScript(t, filepath.Join(bundle, "sqlite", "connector"), "1.2.3")
	bundled, err := Scan(context.Background(), bundle)
	if err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(state, bundled)
	if err != nil {
		t.Fatal(err)
	}
	items, err := store.List()
	if err != nil || len(items) != 1 || items[0].Installed != "" || items[0].State != "not_installed" || !items[0].Installable || items[0].Source != "bundled" {
		t.Fatalf("fresh inventory: %+v err=%v", items, err)
	}
	item, err := store.InstallAction(context.Background(), "sqlite", dependency.ActionInstall)
	if err != nil || item.Installed != "1.2.3" || !item.Healthy || item.State != "ready" || !item.Repairable {
		t.Fatalf("install: %+v err=%v", item, err)
	}
	// Damaged JSON is surfaced as repairable inventory, not a generic unavailable error or fake success.
	if err := os.WriteFile(store.statePath(), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	items, err = store.List()
	if err != nil || len(items) != 1 || items[0].State != "corrupt" || !items[0].Repairable || items[0].Installed != "" || items[0].ErrorCode != dependency.CodeCorruptState {
		t.Fatalf("corrupt inventory: %+v err=%v", items, err)
	}
	repaired, err := store.InstallAction(context.Background(), "sqlite", dependency.ActionRepair)
	if err != nil || !repaired.Healthy || repaired.Installed != "1.2.3" || repaired.State != "ready" {
		t.Fatalf("repair: %+v err=%v", repaired, err)
	}
	raw, err := os.ReadFile(store.statePath())
	if err != nil || !strings.Contains(string(raw), "1.2.3") {
		t.Fatalf("rebuilt state file missing version: %s err=%v", raw, err)
	}
}

func TestBuiltinConnectorIdentityHashAndStaleState(t *testing.T) {
	state := t.TempDir()
	exe := filepath.Join(t.TempDir(), "mawam-fake")
	writeTestConnectorScript(t, exe, "1.2.3")
	bundled, err := ScanBuiltin(context.Background(), exe, []string{"sqlite"})
	if err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(state, bundled)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.InstallAllBuiltin(); err != nil {
		t.Fatal(err)
	}
	items, err := store.List()
	if err != nil || len(items) != 1 || items[0].Installed != "1.2.3" || !items[0].Healthy || items[0].Source != "builtin" || items[0].InstalledSHA256 != bundled["sqlite"].SHA256 {
		t.Fatalf("builtin inventory: %+v err=%v", items, err)
	}
	// Replace the executable bytes while keeping the same reported version: identity change must be detected.
	if err := os.WriteFile(exe, []byte("#!/bin/sh\necho '{\"engine\":\"sqlite\",\"name\":\"SQLite\",\"driver\":\"fakedriver\",\"version\":\"1.2.3\"}'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	items, _ = store.List()
	if len(items) != 1 || items[0].Healthy || items[0].State != "unhealthy" || items[0].ErrorCode != dependency.CodeHealthCheckFailed {
		t.Fatalf("changed binary must not remain healthy: %+v", items)
	}
	if _, err := store.InstallAction(context.Background(), "sqlite", dependency.ActionRepair); err == nil || !errors.Is(err, ErrToolchainChecksum) && dependency.AsError(err) == nil {
		t.Fatalf("expected checksum mismatch on modified packaged binary, got %v", err)
	}
}

func TestScanBuiltinRejectsLauncherAndUnknownEngines(t *testing.T) {
	launcher := filepath.Join(t.TempDir(), "mawam-desktop")
	writeTestConnectorScript(t, launcher, "1.0.0")
	if _, err := ScanBuiltin(context.Background(), launcher, []string{"sqlite"}); err == nil || !strings.Contains(err.Error(), "launcher") && !strings.Contains(err.Error(), "CLI executable") {
		t.Fatalf("expected desktop launcher rejection, got %v", err)
	}
	exe := filepath.Join(t.TempDir(), "mawam")
	writeTestConnectorScript(t, exe, "1.0.0")
	if _, err := ScanBuiltin(context.Background(), exe, []string{"arbitrary-engine"}); err == nil {
		t.Fatal("expected unknown engine rejection")
	}
}
