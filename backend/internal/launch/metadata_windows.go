//go:build windows

package launch

import (
	"errors"
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

func secureInstanceFile(path string) error {
	return verifyWindowsInstanceSecurity(path)
}

func readSecureInstanceFile(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 || info.Mode()&os.ModeIrregular != 0 {
		return nil, fmt.Errorf("instance metadata must be a regular file, not a symlink or reparse point")
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("instance metadata path is not a regular file")
	}
	if err := verifyWindowsInstanceSecurity(path); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(raw) > maxInstanceMetadataBytes {
		return nil, fmt.Errorf("instance metadata is unexpectedly large")
	}
	return raw, nil
}

func verifyWindowsInstanceSecurity(path string) error {
	token, err := windows.OpenCurrentProcessToken()
	if err != nil {
		return fmt.Errorf("open current user token: %w", err)
	}
	defer func() { _ = token.Close() }()
	user, err := token.GetTokenUser()
	if err != nil || user == nil || user.User.Sid == nil {
		return fmt.Errorf("resolve current user SID: %w", err)
	}
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return fmt.Errorf("read Windows metadata security descriptor: %w", err)
	}
	if sd == nil {
		return fmt.Errorf("instance metadata has no Windows security descriptor")
	}
	owner, _, err := sd.Owner()
	if err != nil || owner == nil || !owner.Equals(user.User.Sid) {
		return fmt.Errorf("instance metadata Windows owner is not the current user")
	}
	dacl, defaulted, err := sd.DACL()
	if err != nil || dacl == nil || defaulted {
		return fmt.Errorf("instance metadata Windows DACL is missing or defaulted")
	}
	for i := uint32(0); i < uint32(dacl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil || ace == nil {
			return fmt.Errorf("read Windows metadata DACL entry %d: %w", i, err)
		}
		switch ace.Header.AceType {
		case windows.ACCESS_ALLOWED_ACE_TYPE:
			sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
			if sid.Equals(user.User.Sid) || sid.IsWellKnown(windows.WinLocalSystemSid) || sid.IsWellKnown(windows.WinBuiltinAdministratorsSid) {
				continue
			}
			return fmt.Errorf("instance metadata Windows DACL grants access to an untrusted SID")
		case windows.ACCESS_DENIED_ACE_TYPE:
			continue
		default:
			return fmt.Errorf("instance metadata Windows DACL contains unsupported ACE type %d", ace.Header.AceType)
		}
	}
	return nil
}

func processIdentity(pid int) (string, error) {
	if pid <= 0 {
		return "", errors.New("invalid pid")
	}
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(handle)
	var creation, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(handle, &creation, &exit, &kernel, &user); err != nil {
		return "", err
	}
	return fmt.Sprintf("windows:%d:%d", creation.HighDateTime, creation.LowDateTime), nil
}
