//go:build windows

package sandboxd

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
