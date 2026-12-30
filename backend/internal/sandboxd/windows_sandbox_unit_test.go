//go:build windows

package sandboxd

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestWindowsSandboxPathCanonicalizationAndContainment(t *testing.T) {
	root := t.TempDir()
	child := filepath.Join(root, "sub", "file.txt")
	if err := os.MkdirAll(filepath.Dir(child), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(child, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	canonicalRoot, err := canonicalWindowsSandboxPath(root)
	if err != nil {
		t.Fatalf("canonical root: %v", err)
	}
	canonicalChild, err := canonicalWindowsSandboxPath(child)
	if err != nil {
		t.Fatalf("canonical child: %v", err)
	}
	if !windowsPathContains(canonicalRoot, canonicalChild) {
		t.Fatalf("expected %q to be contained in %q", canonicalChild, canonicalRoot)
	}
	sibling := filepath.Join(root, "sub2", "file.txt")
	if windowsPathContains(root, sibling) {
		t.Fatalf("expected sibling %q not contained in %q", sibling, root)
	}
	for _, bad := range []string{
		`\\server\share\file`,
		`//server/share/file`,
		`C:\temp\name:stream`,
	} {
		if _, err := canonicalWindowsSandboxPath(bad); err == nil {
			t.Fatalf("expected canonicalWindowsSandboxPath(%q) to reject", bad)
		}
	}
	if !windowsSamePath(strings.ToUpper(canonicalRoot), canonicalRoot) {
		t.Fatalf("expected case-insensitive Windows path equality")
	}
}

func TestWindowsSandboxSensitiveGrantPathsRejected(t *testing.T) {
	state := t.TempDir()
	t.Setenv("SANDBOX_STATE_DIR", state)
	if err := os.MkdirAll(windowsSandboxRoot(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := windowsRejectSensitiveGrantPath(windowsSandboxRoot()); err == nil {
		t.Fatalf("expected sandbox state root to be rejected")
	}
	if err := windowsRejectSensitiveGrantPath(filepath.Join(windowsSandboxRoot(), "credentials.json")); err == nil {
		t.Fatalf("expected credentials path to be rejected")
	}
	if home := os.Getenv("USERPROFILE"); home != "" {
		if err := windowsRejectSensitiveGrantPath(home); err == nil {
			t.Fatalf("expected whole user profile to be rejected")
		}
	}
	if sysroot := os.Getenv("SystemRoot"); sysroot != "" {
		if err := windowsRejectSensitiveGrantPath(sysroot); err == nil {
			t.Fatalf("expected system root to be rejected")
		}
	}
}

func TestWindowsJunctionRoundTrip(t *testing.T) {
	base := t.TempDir()
	target := filepath.Join(base, "target")
	linkParent := filepath.Join(base, "links")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(linkParent, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "hello.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(linkParent, "junction")
	if err := createWindowsJunction(target, link); err != nil {
		t.Fatalf("createWindowsJunction: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(link, "hello.txt"))
	if err != nil || string(got) != "hello" {
		t.Fatalf("read through junction = %q, %v", got, err)
	}
	attrs, err := windows.GetFileAttributes(windows.StringToUTF16Ptr(link))
	if err != nil || attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT == 0 {
		t.Fatalf("junction should be a reparse point: attrs=%x err=%v", attrs, err)
	}
	if err := os.Remove(link); err != nil {
		t.Fatalf("remove junction: %v", err)
	}
	if _, err := os.Stat(filepath.Join(target, "hello.txt")); err != nil {
		t.Fatalf("removing junction must not delete target contents: %v", err)
	}
}

func TestWindowsACLGrantPropagationAndCleanup(t *testing.T) {
	base := t.TempDir()
	work := filepath.Join(base, "work")
	if err := os.MkdirAll(filepath.Join(work, "existing"), 0o755); err != nil {
		t.Fatal(err)
	}
	existingFile := filepath.Join(work, "existing", "input.txt")
	if err := os.WriteFile(existingFile, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	accountSID := windowsCurrentUserSID()
	if accountSID == "" {
		t.Fatal("cannot resolve current user SID")
	}
	acct, err := windows.StringToSid(accountSID)
	if err != nil {
		t.Fatal(err)
	}
	_, readCapSID, err := newWindowsCapabilitySID()
	if err != nil {
		t.Fatal(err)
	}
	_, writeCapSID, err := newWindowsCapabilitySID()
	if err != nil {
		t.Fatal(err)
	}
	_, logonSID, err := newWindowsCapabilitySID()
	if err != nil {
		t.Fatal(err)
	}
	grant := &windowsGrantContext{accountSID: acct, logonSID: logonSID, readCapSID: readCapSID, writeCapSID: writeCapSID}
	if err := grant.grantRead(work, true, false); err != nil {
		t.Fatalf("grantRead: %v", err)
	}
	for _, sid := range []*windows.SID{logonSID, writeCapSID} {
		ok, err := windowsDACLAllows(existingFile, []*windows.SID{sid}, windowsWriteMask)
		if err != nil || !ok {
			t.Fatalf("existing child should inherit write ACL for %s: ok=%v err=%v", sid, ok, err)
		}
		ok, err = windowsDACLAllows(work, []*windows.SID{sid}, windowsWriteMask)
		if err != nil || !ok {
			t.Fatalf("work root should have write ACL for %s: ok=%v err=%v", sid, ok, err)
		}
	}
	grant.cleanup()
	for _, sid := range []*windows.SID{logonSID, writeCapSID} {
		ok, err := windowsDACLAllows(work, []*windows.SID{sid}, windowsWriteMask)
		if err != nil || ok {
			t.Fatalf("cleanup should remove explicit ACE for %s from root: ok=%v err=%v", sid, ok, err)
		}
		ok, err = windowsDACLAllows(existingFile, []*windows.SID{sid}, windowsWriteMask)
		if err != nil || ok {
			t.Fatalf("cleanup should remove inherited ACE for %s from existing child: ok=%v err=%v", sid, ok, err)
		}
	}
}

func TestWindowsDriveTraverseExistingAncestors(t *testing.T) {
	base := t.TempDir()
	leaf := filepath.Join(base, "sub", "leaf.txt")
	if err := os.MkdirAll(filepath.Dir(leaf), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(leaf, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	acct, err := windows.StringToSid(windowsCurrentUserSID())
	if err != nil {
		t.Fatal(err)
	}
	_, readCapSID, err := newWindowsCapabilitySID()
	if err != nil {
		t.Fatal(err)
	}
	if err := windowsEnsureAncestorTraverse(leaf, acct, readCapSID); err != nil {
		t.Fatalf("ancestor traverse: %v", err)
	}
}

func TestWindowsRunnerSpecValidation(t *testing.T) {
	valid := windowsRunnerSpec{
		Target:          `C:\Windows\System32\cmd.exe`,
		Args:            []string{`C:\Windows\System32\cmd.exe`, "/c", "echo ok"},
		WorkDir:         `C:\temp\work`,
		WriteCapability: "S-1-5-21-1-2-3-4",
		ReadCapability:  "S-1-5-21-1-2-3-5",
	}
	encoded, err := encodeRunnerSpec(valid)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	decoded, err := decodeRunnerSpec(encoded)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if decoded.Target != valid.Target || decoded.WorkDir != valid.WorkDir || decoded.WriteCapability != valid.WriteCapability {
		t.Fatalf("roundtrip mismatch: %+v", decoded)
	}
	for name, mutate := range map[string]func(*windowsRunnerSpec){
		"relative target":  func(s *windowsRunnerSpec) { s.Target = "cmd.exe" },
		"relative workdir": func(s *windowsRunnerSpec) { s.WorkDir = "work" },
		"missing write":    func(s *windowsRunnerSpec) { s.WriteCapability = "" },
		"missing read":     func(s *windowsRunnerSpec) { s.ReadCapability = "" },
	} {
		spec := valid
		mutate(&spec)
		raw, _ := json.Marshal(spec)
		if _, err := decodeRunnerSpec(base64.StdEncoding.EncodeToString(raw)); err == nil {
			t.Fatalf("%s: expected validation error", name)
		}
	}
}

func TestWindowsEnvBlockFormatting(t *testing.T) {
	block, normalized, err := buildWindowsEnvBlock([]string{
		"Path=C:\\one",
		"PATH=C:\\two",
		"FOO=bar",
		"EMPTY=",
		"INVALID",
	})
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(normalized, "\n")
	lowerJoined := strings.ToLower(joined)
	if strings.Contains(lowerJoined, `path=c:\one`) || !strings.Contains(lowerJoined, `path=c:\two`) || !strings.Contains(joined, "FOO=bar") || !strings.Contains(joined, "EMPTY=") {
		t.Fatalf("unexpected normalized env: %q", normalized)
	}
	if len(block) < 2 || block[len(block)-1] != 0 || block[len(block)-2] != 0 {
		t.Fatalf("environment block must end with double NUL, got tail %v", block[len(block)-4:])
	}
}

func TestWindowsCredentialProtectionRoundTrip(t *testing.T) {
	plain := []byte("MawamTest!2026-" + randHex(4))
	blob, err := dpapiProtect(plain)
	if err != nil {
		t.Fatalf("dpapiProtect: %v", err)
	}
	got, err := dpapiUnprotect(blob)
	if err != nil || string(got) != string(plain) {
		t.Fatalf("dpapiUnprotect = %q, %v", got, err)
	}
}

func TestLSPFileURIWindowsDrivePath(t *testing.T) {
	if got := lspFileURI(`C:\Users\Test User\project`); got != "file:///C:/Users/Test%20User/project" {
		t.Fatalf("lspFileURI = %q", got)
	}
}

func windowsTestShell() string {
	if comspec := os.Getenv("ComSpec"); comspec != "" {
		return comspec
	}
	return filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")
}

func startWindowsWaitTestProcess(t *testing.T, script string) (*exec.Cmd, windows.Handle) {
	t.Helper()
	cmd := exec.Command(windowsTestShell(), "/c", script)
	if err := cmd.Start(); err != nil {
		t.Fatalf("start helper process: %v", err)
	}
	handle, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("open helper process handle: %v", err)
	}
	return cmd, handle
}

func TestWindowsElevationProcessWaitSemantics(t *testing.T) {
	t.Run("returns real exit code", func(t *testing.T) {
		cmd, handle := startWindowsWaitTestProcess(t, "ping -n 2 127.0.0.1 >nul & exit 7")
		defer windows.CloseHandle(handle)
		code, err := waitForElevatedSetupProcess(context.Background(), handle, 15*time.Second)
		_ = cmd.Wait()
		if err != nil {
			t.Fatalf("wait for exited process: %v", err)
		}
		if code != 7 {
			t.Fatalf("exit code = %d, want 7", code)
		}
	})
	t.Run("bounded timeout terminates waiter", func(t *testing.T) {
		cmd, handle := startWindowsWaitTestProcess(t, "ping -n 30 127.0.0.1 >nul")
		defer windows.CloseHandle(handle)
		_, err := waitForElevatedSetupProcess(context.Background(), handle, 150*time.Millisecond)
		_ = cmd.Wait()
		if err == nil || !strings.Contains(err.Error(), "did not finish within") {
			t.Fatalf("expected bounded timeout error, got %v", err)
		}
	})
	t.Run("canceled context fails closed", func(t *testing.T) {
		cmd, handle := startWindowsWaitTestProcess(t, "ping -n 30 127.0.0.1 >nul")
		defer windows.CloseHandle(handle)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := waitForElevatedSetupProcess(ctx, handle, 15*time.Second)
		_ = cmd.Wait()
		if err == nil || !strings.Contains(err.Error(), "wait canceled") {
			t.Fatalf("expected cancellation error, got %v", err)
		}
	})
}

func TestWindowsSandboxSetupRejectsCrossAccountOwnerSID(t *testing.T) {
	if !windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("requires an elevated test process to reach identity validation")
	}
	state := t.TempDir()
	t.Setenv("SANDBOX_STATE_DIR", state)
	other, err := windows.CreateWellKnownSid(windows.WinBuiltinGuestsSid)
	if err != nil {
		t.Fatal(err)
	}
	if err := RunWindowsSandboxSetup(context.Background(), WindowsSetupOptions{OwnerSID: other.String(), StateDir: state}); err == nil || !strings.Contains(err.Error(), "cross-account UAC elevation is not supported") {
		t.Fatalf("expected cross-account identity rejection, got %v", err)
	}
	if _, statErr := os.Stat(windowsSandboxRoot()); !os.IsNotExist(statErr) {
		t.Fatalf("cross-account rejection must happen before creating sandbox state: %v", statErr)
	}
	if err := RunWindowsSandboxSetup(context.Background(), WindowsSetupOptions{OwnerSID: "not-a-sid", StateDir: state}); err == nil || !strings.Contains(err.Error(), "invalid Windows sandbox setup owner SID") {
		t.Fatalf("expected malformed owner SID rejection, got %v", err)
	}
	if _, statErr := os.Stat(windowsSandboxRoot()); !os.IsNotExist(statErr) {
		t.Fatalf("malformed owner rejection must happen before creating sandbox state: %v", statErr)
	}
}
