package launch

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/buildinfo"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
)

func TestInstanceMetadataPermissionsAndRuntimeProof(t *testing.T) {
	inst, err := NewInstance("profile-1", "cli", "http://localhost:8787", "127.0.0.1", "0")
	if err != nil {
		t.Fatal(err)
	}
	var sawSecretHeader bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		challenge := r.Header.Get(IdentityChallengeHeader)
		if r.URL.Path != IdentityPath || !ValidRuntimeChallenge(challenge) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		for _, values := range r.Header {
			for _, value := range values {
				if strings.Contains(value, inst.Token) {
					sawSecretHeader = true
				}
			}
		}
		payload := inst.Identity()
		payload.Proof = RuntimeIdentityProof(inst.Token, challenge, payload)
		_ = json.NewEncoder(w).Encode(payload)
	}))
	defer srv.Close()
	inst.Port = srv.URL[strings.LastIndex(srv.URL, ":")+1:]
	inst.PID = os.Getpid()
	processID, err := ProcessIdentity(inst.PID)
	if err != nil {
		t.Fatal(err)
	}
	inst.ProcessID = processID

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
	if sawSecretHeader {
		t.Fatal("runtime metadata secret was transmitted to the candidate listener")
	}

	// The challenge-response rejects a redirect to a listener that would answer validly.
	redirectTarget := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		payload := inst.Identity()
		payload.Proof = RuntimeIdentityProof(inst.Token, r.Header.Get(IdentityChallengeHeader), payload)
		_ = json.NewEncoder(w).Encode(payload)
	}))
	defer redirectTarget.Close()
	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, redirectTarget.URL+IdentityPath, http.StatusFound)
	}))
	defer redirector.Close()
	redirected := inst
	redirected.Port = redirector.URL[strings.LastIndex(redirector.URL, ":")+1:]
	if err := VerifyRuntime(redirected, true); err == nil || !strings.Contains(err.Error(), "HTTP 302") {
		t.Fatalf("redirecting listener must not verify, got %v", err)
	}

	// PID reuse is detected via OS process identity before contacting any listener.
	reused := inst
	reused.ProcessID = "different-process-start"
	if err := VerifyRuntime(reused, true); err == nil || !strings.Contains(err.Error(), "PID reuse") {
		t.Fatalf("expected PID reuse rejection, got %v", err)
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
	// A listener that returns metadata fields but cannot prove the secret is rejected.
	wrongToken := inst
	wrongToken.Token = strings.Repeat("f", 64)
	if err := VerifyRuntime(wrongToken, true); err == nil || !strings.Contains(err.Error(), "challenge proof") {
		t.Fatalf("expected challenge proof rejection, got %v", err)
	}
	// A listener whose metadata/identity is redirected or has a different challenge fails.
	noChallenge := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		payload := inst.Identity()
		payload.Proof = RuntimeIdentityProof(inst.Token, "wrong-challenge", payload)
		_ = json.NewEncoder(w).Encode(payload)
	}))
	defer noChallenge.Close()
	badProof := inst
	badProof.Port = noChallenge.URL[strings.LastIndex(noChallenge.URL, ":")+1:]
	if err := VerifyRuntime(badProof, true); err == nil || !strings.Contains(err.Error(), "challenge proof") {
		t.Fatalf("expected wrong-challenge proof rejection, got %v", err)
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

func TestLoopbackValidationAndAuthenticatedShutdown(t *testing.T) {
	inst, err := NewInstance("profile-loop", "desktop:x", "http://localhost:8787", "0.0.0.0", "8787")
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateLoopbackInstance(inst); err == nil {
		t.Fatal("wildcard bind host must not pass desktop loopback validation")
	}
	if err := ValidateDesktopConfig(&config.Config{BindHost: "0.0.0.0", Port: "8787", Issuer: "http://localhost:8787"}); err == nil {
		t.Fatal("desktop config with non-loopback bind must be rejected")
	}
	if err := ValidateDesktopConfig(&config.Config{BindHost: "127.0.0.1", Port: "8788", Issuer: "http://localhost:8787"}); err == nil {
		t.Fatal("desktop issuer/listener port mismatch must be rejected")
	}
	if err := ValidateDesktopConfig(&config.Config{BindHost: "127.0.0.1", Port: "8787", Issuer: "https://workspace.example.com"}); err == nil {
		t.Fatal("desktop non-loopback issuer must be rejected")
	}

	inst.BindHost = "127.0.0.1"
	inst.PID = os.Getpid()
	procID, err := ProcessIdentity(inst.PID)
	if err != nil {
		t.Fatal(err)
	}
	inst.ProcessID = procID
	challengeToken := inst.Token
	var shutdownCalls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case IdentityPath:
			payload := inst.Identity()
			payload.Proof = RuntimeIdentityProof(challengeToken, r.Header.Get(IdentityChallengeHeader), payload)
			_ = json.NewEncoder(w).Encode(payload)
		case RuntimeShutdownPath:
			challenge := r.Header.Get(IdentityChallengeHeader)
			want := RuntimeShutdownProof(challengeToken, challenge, inst.InstanceID)
			if r.Header.Get(ShutdownProofHeader) != want || !ValidRuntimeChallenge(challenge) {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			shutdownCalls++
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"status":"shutting_down"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	_, port, _ := net.SplitHostPort(srv.URL[strings.LastIndex(srv.URL, "//")+2:])
	inst.Port = port
	inst.Issuer = "http://localhost:" + port
	if err := RequestAuthenticatedShutdown(inst, true); err != nil {
		t.Fatalf("authenticated shutdown: %v", err)
	}
	if shutdownCalls != 1 {
		t.Fatalf("shutdown calls = %d, want 1", shutdownCalls)
	}
	bad := inst
	bad.Token = strings.Repeat("e", 64)
	if err := RequestAuthenticatedShutdown(bad, true); err == nil {
		t.Fatal("shutdown with wrong token proof must fail")
	}
}

func TestInstanceMetadataRejectsSymlinkAndInsecureFile(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real.json")
	inst, err := NewInstance("profile-symlink", "cli", "http://localhost:8787", "127.0.0.1", "8787")
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteInstance(real, inst); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.json")
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := ReadInstance(link); err == nil {
		t.Fatal("symlink instance metadata must be rejected")
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(real, 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadInstance(real); err == nil || !strings.Contains(err.Error(), "permissions") {
			t.Fatalf("open instance metadata mode must be rejected, got %v", err)
		}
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

func TestTrustedWebViewNavigationPolicyHelpers(t *testing.T) {
	origin := "http://localhost:8787"
	for _, raw := range []string{"http://localhost:8787/", "http://localhost:8787/projects/1?tab=data", "HTTP://LOCALHOST:8787/login"} {
		if !IsTrustedMainFrameURL(origin, raw) {
			t.Fatalf("trusted main-frame URL rejected: %q", raw)
		}
	}
	for _, raw := range []string{
		"https://example.com/", "http://localhost:8788/", "http://127.0.0.1:8787/",
		"javascript:alert(1)", "file:///etc/passwd", "http://user:pass@localhost:8787/",
		"data:text/html,<script>alert(1)</script>", "about:blank", "",
	} {
		if IsTrustedMainFrameURL(origin, raw) {
			t.Fatalf("non-first-party main-frame URL allowed: %q", raw)
		}
	}
	if !IsTrustedSubframeURL(origin, "about:blank") || !IsTrustedSubframeURL(origin, "about:srcdoc") ||
		!IsTrustedSubframeURL(origin, "blob:http://localhost:8787/abc") ||
		!IsTrustedSubframeURL(origin, "data:text/html,ok") ||
		!IsTrustedSubframeURL(origin, "http://localhost:8787/api/v1/runtime/p1/") {
		t.Fatal("valid preview frame URL rejected")
	}
	if IsTrustedSubframeURL(origin, "https://evil.example/") || IsTrustedSubframeURL(origin, "javascript:alert(1)") {
		t.Fatal("untrusted subframe URL allowed")
	}
	if !IsDesktopBootstrapURL("http://localhost:8787"+DesktopBootstrapPath) ||
		IsDesktopBootstrapURL("http://localhost:8787/") ||
		IsDesktopBootstrapURL("http://localhost:8787/api/v1/desktop/bootstrap-other") {
		t.Fatal("desktop bootstrap path matching is too broad or too narrow")
	}
}

func TestBridgeMessageOriginPolicyRejectsPreviewAndForeignFrames(t *testing.T) {
	origin := "http://localhost:8787"
	if !BridgeMessageOriginAllowed("darwin", origin, origin+"/", "", true) {
		t.Fatal("trusted macOS main frame should be accepted")
	}
	if BridgeMessageOriginAllowed("darwin", origin, origin+"/", "", false) {
		t.Fatal("macOS preview/subframe message must be rejected")
	}
	if BridgeMessageOriginAllowed("windows", origin, "http://localhost:8788/", origin+"/projects", false) {
		t.Fatal("Windows untrusted posting frame must be rejected even with trusted top origin")
	}
	if BridgeMessageOriginAllowed("windows", origin, "about:blank", origin+"/projects", false) {
		t.Fatal("Windows preview about:blank frame must be rejected")
	}
	if BridgeMessageOriginAllowed("windows", origin, "https://evil.example/", origin+"/", false) {
		t.Fatal("Windows external frame must be rejected")
	}
	if !BridgeMessageOriginAllowed("windows", origin, origin+"/", origin+"/projects", true) {
		t.Fatal("Windows trusted main frame should be accepted")
	}
	if BridgeMessageOriginAllowed("windows", origin, origin+"/", "", true) {
		t.Fatal("Windows message without top-level source must be rejected")
	}
	if BridgeMessageOriginAllowed("linux", origin, origin+"/", "", true) {
		t.Fatal("Linux generic Wails raw bridge must be rejected")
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

func TestDesktopSingleWindowLockIsNonBlockingAndReusable(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "mawam.desktop.lock")
	release, acquired, err := TryAcquireDesktopLock(lockPath)
	if err != nil || !acquired {
		t.Fatalf("first desktop lock acquired=%v, err=%v", acquired, err)
	}
	secondRelease, secondAcquired, err := TryAcquireDesktopLock(lockPath)
	if err != nil || secondAcquired {
		t.Fatalf("second desktop lock acquired=%v err=%v, want busy", secondAcquired, err)
	}
	secondRelease()
	release()
	thirdRelease, thirdAcquired, err := TryAcquireDesktopLock(lockPath)
	if err != nil || !thirdAcquired {
		t.Fatalf("desktop lock after release acquired=%v err=%v", thirdAcquired, err)
	}
	thirdRelease()
}

func TestProcessAliveTreatsZombieAsExited(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX zombie semantics do not apply on Windows")
	}
	cmd := exec.Command("/bin/sh", "-c", "exit 0")
	if err := cmd.Start(); err != nil {
		t.Skipf("cannot start helper process: %v", err)
	}
	pid := cmd.Process.Pid
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && ProcessAlive(pid) {
		time.Sleep(20 * time.Millisecond)
	}
	alive := ProcessAlive(pid)
	_ = cmd.Wait()
	if alive {
		t.Fatalf("exited zombie process %d must not be reported alive", pid)
	}
}
