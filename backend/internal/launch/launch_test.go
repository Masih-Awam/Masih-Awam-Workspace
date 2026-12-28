package launch

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/buildinfo"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
)

func TestInstanceMetadataPermissionsAndRuntimeProof(t *testing.T) {
	inst, err := NewInstance("profile-1", "cli", "http://localhost:8787", "127.0.0.1", "0")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != IdentityPath || r.Header.Get(IdentityTokenHeader) != inst.Token {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(inst.Identity())
	}))
	defer srv.Close()
	inst.Port = srv.URL[strings.LastIndex(srv.URL, ":")+1:]
	inst.PID = os.Getpid()

	path := filepath.Join(t.TempDir(), "instance.json")
	if err := WriteInstance(path, inst); err != nil {
		t.Fatal(err)
	}
	read, err := ReadInstance(path)
	if err != nil {
		t.Fatalf("ReadInstance: %v", err)
	}
	if read.InstanceID != inst.InstanceID || read.Token != inst.Token {
		t.Fatal("instance round trip mismatch")
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm()&0o077 != 0 {
			t.Fatalf("instance metadata mode too open: %o", info.Mode().Perm())
		}
		if err := os.Chmod(path, 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadInstance(path); err == nil || !strings.Contains(err.Error(), "permissions") {
			t.Fatalf("expected open permissions rejection, got %v", err)
		}
		if err := os.Chmod(path, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := VerifyRuntime(inst, true); err != nil {
		t.Fatalf("VerifyRuntime: %v", err)
	}

	// A listener returning HTTP 200 but not the metadata token is rejected.
	spoof := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer spoof.Close()
	spoofInst := inst
	spoofInst.Port = spoof.URL[strings.LastIndex(spoof.URL, ":")+1:]
	if err := VerifyRuntime(spoofInst, true); err == nil {
		t.Fatal("spoofed health listener must not verify")
	}

	// Another instance's token/identity mismatch is rejected.
	wrongPort := srv.URL[strings.LastIndex(srv.URL, ":")+1:]
	wrong := inst
	wrong.Port = wrongPort
	wrong.InstanceID = "different-instance"
	if err := VerifyRuntime(wrong, true); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("expected identity mismatch, got %v", err)
	}

	// Incompatible running version/revision is reported clearly when required.
	prevVersion, prevRevision := buildinfo.Version, buildinfo.Revision
	t.Cleanup(func() { buildinfo.Version, buildinfo.Revision = prevVersion, prevRevision })
	buildinfo.Version, buildinfo.Revision = "0.1.1", "new-revision"
	err = VerifyRuntime(inst, true)
	if err == nil || !strings.Contains(err.Error(), "incompatible") || !strings.Contains(err.Error(), "mawam stop") {
		t.Fatalf("expected incompatible error, got %v", err)
	}
	if err := VerifyRuntime(inst, false); err != nil {
		t.Fatalf("non-compatible check should still verify identity: %v", err)
	}

	// Dead PID is rejected without touching any port.
	dead := inst
	dead.PID = 99999999
	if err := VerifyRuntime(dead, true); err == nil {
		t.Fatal("dead runtime pid must not verify")
	}

	// Removing cleanup only deletes the matching instance.
	RemoveInstanceIfOwned(path, "other")
	if _, err := os.Stat(path); err != nil {
		t.Fatal("mismatched cleanup deleted instance metadata")
	}
	RemoveInstanceIfOwned(path, inst.InstanceID)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("matching cleanup did not delete metadata")
	}
}

func TestValidateExternalURLAndBridgeMessage(t *testing.T) {
	good := []string{"https://masihawam.com/oidc", "http://localhost:8787/api/v1/auth/desktop/authorize?tx=abc", "https://github.com/a/b?x=1#y"}
	for _, raw := range good {
		if got, err := ValidateExternalURL(raw); err != nil || got == "" {
			t.Fatalf("ValidateExternalURL(%q) = %q, %v", raw, got, err)
		}
	}
	bad := []string{"", "javascript:alert(1)", "file:///etc/passwd", "data:text/html,x", "https://user:pass@example.com", "https://example.com/a b", "mailto:a@b.c"}
	for _, raw := range bad {
		if _, err := ValidateExternalURL(raw); err == nil {
			t.Fatalf("ValidateExternalURL(%q) should fail", raw)
		}
	}

	if got, ok := ParseOpenExternalMessage("mawam-desktop:abc123:open-external:https://example.com/x", "abc123"); !ok || got != "https://example.com/x" {
		t.Fatalf("valid bridge message rejected: %q %v", got, ok)
	}
	for _, msg := range []string{
		"mawam-desktop:wrong:open-external:https://example.com",
		"mawam-desktop:abc123:open-external:javascript:alert(1)",
		"wails:drag",
		"mawam-desktop:abc123:other:https://example.com",
	} {
		if _, ok := ParseOpenExternalMessage(msg, "abc123"); ok {
			t.Fatalf("bridge message %q should be rejected", msg)
		}
	}

	if !IsAllowedBridgeOrigin("http://localhost:8787", "http://localhost:8787/projects", "http://localhost:8787/projects", true, true) {
		t.Fatal("first-party main frame origin should be allowed")
	}
	if IsAllowedBridgeOrigin("http://localhost:8787", "http://localhost:8788/projects", "", false, false) {
		t.Fatal("different port must be rejected")
	}
	if IsAllowedBridgeOrigin("http://localhost:8787", "http://localhost:8787/projects", "", false, true) {
		t.Fatal("child frame must be rejected when main frame is required")
	}
	if IsAllowedBridgeOrigin("http://localhost:8787", "http://localhost:8787/x", "https://evil.example", false, false) {
		t.Fatal("untrusted top origin must be rejected")
	}
}

func TestResolveDesktopBinaryNeverFallsBackToBrowser(t *testing.T) {
	t.Setenv("MAWAM_DESKTOP_BIN", "")
	dir := t.TempDir()
	cli := filepath.Join(dir, "mawam")
	if err := os.WriteFile(cli, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Empty PATH so PATH lookup cannot pick up a host-installed desktop binary.
	t.Setenv("PATH", dir)
	if _, err := ResolveDesktopBinary(cli, runtime.GOOS); err == nil || !strings.Contains(err.Error(), "desktop components are not installed") || !strings.Contains(err.Error(), "never substitutes a browser") {
		t.Fatalf("expected truthful missing-desktop error, got %v", err)
	}
	desktop := filepath.Join(dir, DesktopBinaryName(runtime.GOOS))
	if err := os.WriteFile(desktop, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	resolved, err := ResolveDesktopBinary(cli, runtime.GOOS)
	if err != nil || resolved != desktop {
		t.Fatalf("ResolveDesktopBinary sibling = %q, %v", resolved, err)
	}
	t.Setenv("MAWAM_DESKTOP_BIN", filepath.Join(dir, "missing"))
	if _, err := ResolveDesktopBinary(cli, runtime.GOOS); err == nil || !strings.Contains(err.Error(), "not a usable desktop executable") {
		t.Fatalf("expected invalid override error, got %v", err)
	}
}

func TestProfileIDAndLoopbackIssuer(t *testing.T) {
	paths := config.XDGPaths{DataDir: "/tmp/a/data", StateDir: "/tmp/a/state", ConfigDir: "/tmp/a/config"}
	cfg := &config.Config{DBDriver: "sqlite", DBDSN: "/tmp/a/data/app.db"}
	id := ProfileID(paths, cfg)
	if len(id) != 32 {
		t.Fatalf("profile id length = %d", len(id))
	}
	other := paths
	other.DataDir = "/tmp/b/data"
	if ProfileID(other, cfg) == id {
		t.Fatal("different profiles must not share an id")
	}
	if !IsLoopbackURL("http://localhost:8787") || !IsLoopbackURL("http://127.0.0.1:8787") || !IsLoopbackURL("http://[::1]:8787") {
		t.Fatal("loopback issuers should be accepted")
	}
	if IsLoopbackURL("https://workspace.example.com") || IsLoopbackURL("http://localhost.evil.example") {
		t.Fatal("non-loopback issuers must be rejected")
	}
}
