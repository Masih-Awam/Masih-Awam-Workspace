//go:build windows

package sandboxd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

func platformExeName(name string) string {
	if strings.HasSuffix(strings.ToLower(name), ".exe") {
		return name
	}
	return name + ".exe"
}

func goBinaryFileName() string    { return "go.exe" }
func goplsBinaryFileName() string { return "gopls.exe" }

var windowsUntrustedWriteMask = windows.ACCESS_MASK(windows.FILE_WRITE_DATA | windows.FILE_APPEND_DATA |
	windows.FILE_WRITE_EA | windows.FILE_WRITE_ATTRIBUTES | windows.DELETE | fileDeleteChild |
	windows.WRITE_DAC | windows.WRITE_OWNER)

func trustedWindowsObject(path string) error {
	var untrusted []*windows.SID
	for _, sidStr := range []string{"S-1-1-0", "S-1-5-32-545", "S-1-5-11", "S-1-5-4", "S-1-5-7"} {
		if sid, err := windows.StringToSid(sidStr); err == nil {
			untrusted = append(untrusted, sid)
		}
	}
	if ok, err := windowsDACLAllows(path, untrusted, windowsUntrustedWriteMask); err == nil && ok {
		return fmt.Errorf("%w: executable/root %s is writable by an untrusted local group", ErrMissingPrerequisite, path)
	}
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err == nil && sd != nil {
		owner, _, oerr := sd.Owner()
		if oerr == nil && owner != nil {
			ownerStr := owner.String()
			cur := windowsCurrentUserSID()
			systemSID, _ := windows.CreateWellKnownSid(windows.WinLocalSystemSid)
			adminSID, _ := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
			trustedInstaller := "S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464"
			if !strings.EqualFold(ownerStr, cur) && !strings.EqualFold(ownerStr, trustedInstaller) &&
				(systemSID == nil || !windows.EqualSid(owner, systemSID)) &&
				(adminSID == nil || !windows.EqualSid(owner, adminSID)) {
				return fmt.Errorf("%w: executable/root %s has untrusted owner %s", ErrMissingPrerequisite, path, ownerStr)
			}
		}
	}
	return nil
}

func trustedGoExecutablePermissions(path string, info os.FileInfo) error {
	if info.IsDir() || !strings.HasSuffix(strings.ToLower(info.Name()), ".exe") {
		return fmt.Errorf("%w: Go compiler is not an executable regular file: %s", ErrMissingPrerequisite, path)
	}
	return trustedWindowsObject(path)
}

func trustedGoRootPermissions(path string, info os.FileInfo) error {
	if !info.IsDir() {
		return fmt.Errorf("%w: Go compiler GOROOT is not a directory: %s", ErrMissingPrerequisite, path)
	}
	return trustedWindowsObject(path)
}

func platformPathsEqual(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

var _ = errors.Is
