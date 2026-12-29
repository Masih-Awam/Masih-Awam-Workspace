//go:build windows

package launch

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

type tokenOwnerInfo struct {
	Owner *windows.SID
}

func secureInstanceFile(path string) error {
	if err := setWindowsInstanceSecurity(path); err != nil {
		return err
	}
	return verifyWindowsInstanceSecurity(path)
}

func currentTokenOwnerSID(token windows.Token) (*windows.SID, error) {
	n := uint32(64)
	for {
		buf := make([]byte, n)
		err := windows.GetTokenInformation(token, windows.TokenOwner, &buf[0], uint32(len(buf)), &n)
		if err == nil {
			if n < uint32(unsafe.Sizeof(tokenOwnerInfo{})) {
				return nil, errors.New("token default owner buffer is truncated")
			}
			info := (*tokenOwnerInfo)(unsafe.Pointer(&buf[0]))
			if info.Owner == nil || !info.Owner.IsValid() {
				return nil, errors.New("token default owner SID is invalid")
			}
			return info.Owner.Copy()
		}
		if err != windows.ERROR_INSUFFICIENT_BUFFER || n <= uint32(len(buf)) {
			return nil, err
		}
	}
}

func isTrustedWindowsOwner(owner, userSID, tokenOwnerSID *windows.SID) bool {
	if owner == nil || userSID == nil {
		return false
	}
	if owner.Equals(userSID) {
		return true
	}
	return tokenOwnerSID != nil &&
		owner.Equals(tokenOwnerSID) &&
		(tokenOwnerSID.IsWellKnown(windows.WinBuiltinAdministratorsSid) || tokenOwnerSID.IsWellKnown(windows.WinLocalSystemSid))
}

func setWindowsInstanceSecurity(path string) error {
	token, err := windows.OpenCurrentProcessToken()
	if err != nil {
		return fmt.Errorf("open current user token: %w", err)
	}
	defer func() { _ = token.Close() }()
	user, err := token.GetTokenUser()
	if err != nil || user == nil || user.User.Sid == nil {
		return fmt.Errorf("resolve current user SID: %w", err)
	}
	systemSID, err := windows.CreateWellKnownSid(windows.WinLocalSystemSid)
	if err != nil {
		return fmt.Errorf("create SYSTEM SID: %w", err)
	}
	adminsSID, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		return fmt.Errorf("create Administrators SID: %w", err)
	}
	trustees := []struct {
		sid   *windows.SID
		ttype windows.TRUSTEE_TYPE
	}{
		{sid: user.User.Sid, ttype: windows.TRUSTEE_IS_USER},
		{sid: systemSID, ttype: windows.TRUSTEE_IS_WELL_KNOWN_GROUP},
		{sid: adminsSID, ttype: windows.TRUSTEE_IS_WELL_KNOWN_GROUP},
	}
	var pinner runtime.Pinner
	defer pinner.Unpin()
	entries := make([]windows.EXPLICIT_ACCESS, 0, len(trustees))
	for _, t := range trustees {
		pinner.Pin(t.sid)
		entries = append(entries, windows.EXPLICIT_ACCESS{
			AccessPermissions: windows.GENERIC_ALL,
			AccessMode:        windows.GRANT_ACCESS,
			Inheritance:       windows.NO_INHERITANCE,
			Trustee: windows.TRUSTEE{
				TrusteeForm:  windows.TRUSTEE_IS_SID,
				TrusteeType:  t.ttype,
				TrusteeValue: windows.TrusteeValueFromSID(t.sid),
			},
		})
	}
	acl, err := windows.ACLFromEntries(entries, nil)
	if err != nil {
		return fmt.Errorf("build Windows metadata DACL: %w", err)
	}
	secInfo := windows.SECURITY_INFORMATION(windows.DACL_SECURITY_INFORMATION | windows.PROTECTED_DACL_SECURITY_INFORMATION)
	if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, secInfo, nil, nil, acl, nil); err != nil {
		return fmt.Errorf("protect Windows metadata DACL: %w", err)
	}
	return nil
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
	tokenOwnerSID, err := currentTokenOwnerSID(token)
	if err != nil {
		return fmt.Errorf("resolve current token default owner SID: %w", err)
	}
	owner, _, err := sd.Owner()
	if err != nil || !isTrustedWindowsOwner(owner, user.User.Sid, tokenOwnerSID) {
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
