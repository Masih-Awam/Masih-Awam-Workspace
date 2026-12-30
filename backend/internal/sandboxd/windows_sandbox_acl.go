//go:build windows

package sandboxd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	fileDeleteChild = 0x00000040
	accessAllowed   = 0
	inheritOnlyACE  = 0x08
)

type windowsACLCleanup struct {
	path string
	sids []*windows.SID
}

func (c windowsACLCleanup) run() {
	if c.path == "" || len(c.sids) == 0 {
		return
	}
	_ = windowsRemoveExplicitACEs(c.path, c.sids)
}

var windowsDrivePathRe = regexp.MustCompile(`^[A-Za-z]:[\\/]`)

// canonicalWindowsSandboxPath normalizes path aliases (8.3 short names, case, junctions,
// symlinks and forward slashes) and rejects device/UNC paths that are outside local drive policy.
func canonicalWindowsSandboxPath(path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New("empty Windows sandbox path")
	}
	if strings.ContainsRune(path, 0) {
		return "", errors.New("NUL byte in Windows sandbox path")
	}
	if strings.HasPrefix(path, `\\`) || strings.HasPrefix(path, `//`) {
		return "", fmt.Errorf("UNC or device path is not allowed for Windows sandbox grants: %q", path)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	abs = filepath.Clean(abs)
	if !windowsDrivePathRe.MatchString(abs) {
		return "", fmt.Errorf("path is not on a local drive: %q", path)
	}
	if idx := strings.IndexRune(abs[len(filepath.VolumeName(abs)):], ':'); idx >= 0 {
		return "", fmt.Errorf("alternate data stream path is not allowed: %q", path)
	}
	resolved, rerr := windowsFinalPath(abs)
	if rerr != nil {
		if errors.Is(rerr, os.ErrNotExist) {
			// Resolve the deepest existing parent so aliases in the existing prefix are normalized.
			parent := filepath.Dir(abs)
			if resolvedParent, perr := windowsFinalPath(parent); perr == nil {
				resolved = filepath.Join(resolvedParent, filepath.Base(abs))
			} else {
				resolved = abs
			}
		} else {
			return "", rerr
		}
	}
	resolved = filepath.Clean(resolved)
	if !windowsDrivePathRe.MatchString(resolved) {
		return "", fmt.Errorf("resolved path is outside a local drive: %q", path)
	}
	if long, lerr := windowsGetLongPathName(resolved); lerr == nil && long != "" {
		resolved = filepath.Clean(long)
	}
	return resolved, nil
}

func windowsFinalPath(path string) (string, error) {
	p16, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	h, err := windows.CreateFile(p16, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
			return "", os.ErrNotExist
		}
		return "", fmt.Errorf("open %s for canonical path: %w", path, err)
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, 1024)
	for {
		n, ferr := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), 0)
		if ferr != nil {
			return "", fmt.Errorf("GetFinalPathNameByHandle %s: %w", path, ferr)
		}
		if int(n) >= len(buf) {
			buf = make([]uint16, int(n)+2)
			continue
		}
		got := windows.UTF16ToString(buf[:n])
		switch {
		case strings.HasPrefix(got, "\\\\?\\"):
			got = strings.TrimPrefix(got, "\\\\?\\")
		case strings.HasPrefix(got, "\\??\\"):
			got = strings.TrimPrefix(got, "\\??\\")
		}
		if strings.HasPrefix(got, "UNC\\") || strings.HasPrefix(got, "\\\\") {
			return "", fmt.Errorf("resolved path is a UNC/device path: %q", got)
		}
		return filepath.Clean(got), nil
	}
}

func windowsGetLongPathName(path string) (string, error) {
	kernel32 := windows.NewLazySystemDLL("kernel32.dll")
	proc := kernel32.NewProc("GetLongPathNameW")
	p16, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	buf := make([]uint16, 512)
	for {
		r1, _, e1 := proc.Call(uintptr(unsafe.Pointer(p16)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if r1 == 0 {
			if len(buf) >= 32768 {
				return "", e1
			}
			buf = make([]uint16, 32768)
			continue
		}
		if int(r1) >= len(buf) {
			buf = make([]uint16, int(r1)+2)
			continue
		}
		runtime.KeepAlive(p16)
		return windows.UTF16ToString(buf[:int(r1)]), nil
	}
}

func windowsSamePath(a, b string) bool {
	ca, errA := canonicalWindowsSandboxPath(a)
	cb, errB := canonicalWindowsSandboxPath(b)
	if errA == nil && errB == nil {
		return strings.EqualFold(ca, cb)
	}
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

func windowsPathContains(root, child string) bool {
	cr, err1 := canonicalWindowsSandboxPath(root)
	cc, err2 := canonicalWindowsSandboxPath(child)
	if err1 != nil || err2 != nil {
		cr, cc = filepath.Clean(root), filepath.Clean(child)
	}
	cr = strings.TrimRight(cr, `\/`)
	cc = strings.TrimRight(cc, `\/`)
	if strings.EqualFold(cr, cc) {
		return true
	}
	return strings.HasPrefix(strings.ToLower(cc), strings.ToLower(cr)+`\`)
}

func windowsRejectSensitiveGrantPath(path string) error {
	root := windowsSandboxRoot()
	if windowsPathContains(path, root) || windowsSamePath(path, root) {
		return fmt.Errorf("refusing to grant sandbox access to protected credential state: %s", path)
	}
	if windowsPathContains(path, windowsSandboxCredentialsPath()) || windowsSamePath(path, windowsSandboxCredentialsPath()) {
		return fmt.Errorf("refusing to grant sandbox access to sandbox credentials: %s", path)
	}
	if strings.EqualFold(filepath.Clean(path), filepath.Clean(os.Getenv("USERPROFILE"))) {
		return errors.New("refusing to grant sandbox access to the whole user profile")
	}
	if c := filepath.Clean(os.Getenv("SystemRoot")); c != "." && strings.EqualFold(filepath.Clean(path), c) {
		return errors.New("refusing to grant sandbox access to the Windows system root")
	}
	return nil
}

func windowsGrantACE(path string, sids []*windows.SID, mask windows.ACCESS_MASK, inheritance uint32) error {
	if len(sids) == 0 {
		return nil
	}
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return fmt.Errorf("read DACL %s: %w", path, err)
	}
	if sd == nil {
		return fmt.Errorf("read DACL %s: empty security descriptor", path)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return fmt.Errorf("read DACL %s: %w", path, err)
	}
	entries := make([]windows.EXPLICIT_ACCESS, 0, len(sids))
	for _, sid := range sids {
		entries = append(entries, windows.EXPLICIT_ACCESS{
			AccessPermissions: mask,
			AccessMode:        windows.GRANT_ACCESS,
			Inheritance:       inheritance,
			Trustee: windows.TRUSTEE{
				TrusteeForm:  windows.TRUSTEE_IS_SID,
				TrusteeType:  windows.TRUSTEE_IS_UNKNOWN,
				TrusteeValue: windows.TrusteeValueFromSID(sid),
			},
		})
	}
	newACL, err := windows.ACLFromEntries(entries, dacl)
	if err != nil {
		return fmt.Errorf("build DACL %s: %w", path, err)
	}
	runtime.KeepAlive(sids)
	if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION, nil, nil, newACL, nil); err != nil {
		return fmt.Errorf("set DACL %s: %w", path, err)
	}
	return nil
}

func windowsRemoveExplicitACEs(path string, sids []*windows.SID) error {
	if len(sids) == 0 {
		return nil
	}
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	if sd == nil {
		return nil
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	entries := make([]windows.EXPLICIT_ACCESS, 0, len(sids))
	for _, sid := range sids {
		entries = append(entries, windows.EXPLICIT_ACCESS{
			AccessMode: windows.REVOKE_ACCESS,
			Trustee: windows.TRUSTEE{
				TrusteeForm:  windows.TRUSTEE_IS_SID,
				TrusteeType:  windows.TRUSTEE_IS_UNKNOWN,
				TrusteeValue: windows.TrusteeValueFromSID(sid),
			},
		})
	}
	newACL, err := windows.ACLFromEntries(entries, dacl)
	if err != nil {
		return err
	}
	runtime.KeepAlive(sids)
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION, nil, nil, newACL, nil)
}

func windowsDACLAllows(path string, sids []*windows.SID, mask windows.ACCESS_MASK) (bool, error) {
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return false, err
	}
	if sd == nil {
		return false, nil
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return false, err
	}
	if dacl == nil {
		return true, nil // NULL DACL grants everyone full access
	}
	header := (*aclHeader)(unsafe.Pointer(dacl))
	if header.AclSize < 8 || int(header.AclSize) > 65535 {
		return false, errors.New("invalid DACL size")
	}
	base := uintptr(unsafe.Pointer(dacl))
	off := uintptr(8)
	for i := uint16(0); i < header.AceCount; i++ {
		if off+4 > uintptr(header.AclSize) {
			return false, errors.New("truncated DACL ACE header")
		}
		ah := (*aceHeader)(unsafe.Add(unsafe.Pointer(dacl), off))
		if ah.AceSize < 8 || off+uintptr(ah.AceSize) > uintptr(header.AclSize) {
			return false, errors.New("invalid DACL ACE size")
		}
		if ah.AceType == accessAllowed && ah.AceFlags&inheritOnlyACE == 0 {
			aceMask := *(*uint32)(unsafe.Add(unsafe.Pointer(dacl), off+4))
			sid := (*windows.SID)(unsafe.Add(unsafe.Pointer(dacl), off+8))
			if ac := uint32(aceMask) & uint32(mask); ac == uint32(mask) {
				for _, want := range sids {
					if want != nil && windows.EqualSid(sid, want) {
						return true, nil
					}
				}
			}
		}
		off += uintptr(ah.AceSize)
	}
	_ = base
	return false, nil
}

type aclHeader struct {
	Revision byte
	Sbz1     byte
	AclSize  uint16
	AceCount uint16
	Sbz2     uint16
}

type aceHeader struct {
	AceType  byte
	AceFlags byte
	AceSize  uint16
}

// windowsEnsureAncestorTraverse grants minimal traverse/read-attributes rights (never list/read)
// on ancestor directories owned by the real user, and verifies existing OS ACLs cover the rest.
func windowsEnsureAncestorTraverse(target string, accountSID, readCapSID *windows.SID) error {
	target = filepath.Clean(target)
	vol := filepath.VolumeName(target)
	if vol == "" {
		return fmt.Errorf("cannot resolve volume for %s", target)
	}
	ancestors := []string{}
	cur := filepath.Dir(target)
	for {
		if cur == "" || cur == "." || strings.EqualFold(cur, filepath.Dir(cur)) {
			break
		}
		ancestors = append(ancestors, cur)
		if strings.EqualFold(cur, vol+`\`) {
			break
		}
		next := filepath.Dir(cur)
		if strings.EqualFold(next, cur) {
			break
		}
		cur = next
	}
	usersSID, _ := windows.CreateWellKnownSid(windows.WinBuiltinUsersSid)
	authSID, _ := windows.CreateWellKnownSid(windows.WinAuthenticatedUserSid)
	everyoneSID, _ := windows.CreateWellKnownSid(windows.WinWorldSid)
	normalSIDs := []*windows.SID{accountSID, usersSID, authSID, everyoneSID}
	restrictedSIDs := []*windows.SID{readCapSID, usersSID, authSID, everyoneSID}
	const traverseMask = windows.ACCESS_MASK(windows.FILE_TRAVERSE | windows.FILE_READ_ATTRIBUTES | windows.SYNCHRONIZE)
	// Ancestor traversal is granted on each ancestor directory itself without
	// inheritance so the ACE never propagates across the rest of the user profile.
	const inherit uint32 = 0
	for i := len(ancestors) - 1; i >= 0; i-- {
		dir := ancestors[i]
		info, err := os.Stat(dir)
		if err != nil {
			return fmt.Errorf("inspect ancestor %s: %w", dir, err)
		}
		if !info.IsDir() {
			return fmt.Errorf("ancestor is not a directory: %s", dir)
		}
		normalOK, _ := windowsDACLAllows(dir, normalSIDs, traverseMask)
		restrictedOK, _ := windowsDACLAllows(dir, restrictedSIDs, traverseMask)
		if normalOK && restrictedOK {
			continue
		}
		var grantSIDs []*windows.SID
		if !normalOK && accountSID != nil {
			grantSIDs = append(grantSIDs, accountSID)
		}
		if !restrictedOK && readCapSID != nil {
			grantSIDs = append(grantSIDs, readCapSID)
		}
		if len(grantSIDs) > 0 {
			_ = windowsGrantACE(dir, grantSIDs, traverseMask, inherit)
		}
		normalOK, _ = windowsDACLAllows(dir, normalSIDs, traverseMask)
		restrictedOK, _ = windowsDACLAllows(dir, restrictedSIDs, traverseMask)
		if !normalOK || !restrictedOK {
			return fmt.Errorf("sandbox account cannot traverse ancestor %s; grant traverse/read-attributes permission to the sandbox group and retry", dir)
		}
	}
	return nil
}

var windowsReadMask = windows.ACCESS_MASK(windows.FILE_GENERIC_READ | windows.FILE_GENERIC_EXECUTE)
var windowsWriteMask = windows.ACCESS_MASK(windows.FILE_GENERIC_READ | windows.FILE_GENERIC_WRITE | windows.FILE_GENERIC_EXECUTE | windows.DELETE | fileDeleteChild)

type windowsGrantContext struct {
	accountSID  *windows.SID
	logonSID    *windows.SID // per-launch logon session SID for private access
	readCapSID  *windows.SID
	writeCapSID *windows.SID // per-workload capability SID
	cleanups    []windowsACLCleanup
}

func (g *windowsGrantContext) grantRead(path string, writable bool, persistentShared bool) error {
	canonical, err := canonicalWindowsSandboxPath(path)
	if err != nil {
		return err
	}
	if err := windowsRejectSensitiveGrantPath(canonical); err != nil {
		return err
	}
	targetInfo, err := os.Stat(canonical)
	if err != nil {
		return fmt.Errorf("grant path %s: %w", canonical, err)
	}
	if err := windowsEnsureAncestorTraverse(canonical, g.accountSID, g.readCapSID); err != nil {
		return err
	}
	mask := windowsReadMask
	if writable {
		mask = windowsWriteMask
	}
	var inherit uint32
	if targetInfo.IsDir() {
		inherit = windows.OBJECT_INHERIT_ACE | windows.CONTAINER_INHERIT_ACE
	}
	usersSID, _ := windows.CreateWellKnownSid(windows.WinBuiltinUsersSid)
	authSID, _ := windows.CreateWellKnownSid(windows.WinAuthenticatedUserSid)
	everyoneSID, _ := windows.CreateWellKnownSid(windows.WinWorldSid)
	if persistentShared {
		normalSIDs := []*windows.SID{g.accountSID, usersSID, authSID, everyoneSID}
		restrictedSIDs := []*windows.SID{g.readCapSID, usersSID, authSID, everyoneSID}
		normalOK, _ := windowsDACLAllows(canonical, normalSIDs, mask)
		restrictedOK, _ := windowsDACLAllows(canonical, restrictedSIDs, mask)
		if normalOK && restrictedOK {
			return nil
		}
		var grantSIDs []*windows.SID
		if !normalOK && g.accountSID != nil {
			grantSIDs = append(grantSIDs, g.accountSID)
		}
		if !restrictedOK && g.readCapSID != nil {
			grantSIDs = append(grantSIDs, g.readCapSID)
		}
		if len(grantSIDs) == 0 {
			return fmt.Errorf("sandbox has no shared read capability for %s", canonical)
		}
		if err := windowsGrantACE(canonical, grantSIDs, mask, inherit); err != nil {
			nOK, _ := windowsDACLAllows(canonical, normalSIDs, mask)
			rOK, _ := windowsDACLAllows(canonical, restrictedSIDs, mask)
			if nOK && rOK {
				return nil
			}
			return fmt.Errorf("grant shared read access on %s: %w", canonical, err)
		}
		if nOK, _ := windowsDACLAllows(canonical, normalSIDs, mask); !nOK {
			return fmt.Errorf("granted shared ACL on %s but sandbox account token check still fails", canonical)
		}
		if rOK, _ := windowsDACLAllows(canonical, restrictedSIDs, mask); !rOK {
			return fmt.Errorf("granted shared ACL on %s but restricted token check still fails", canonical)
		}
		return nil
	}
	if g.logonSID == nil {
		return fmt.Errorf("Windows sandbox grant for %s is missing the workload logon SID", canonical)
	}
	normalSIDs := []*windows.SID{g.logonSID, usersSID, authSID, everyoneSID}
	restrictedSIDs := []*windows.SID{g.writeCapSID, g.logonSID, usersSID, authSID, everyoneSID}
	normalOK, _ := windowsDACLAllows(canonical, normalSIDs, mask)
	restrictedOK, _ := windowsDACLAllows(canonical, restrictedSIDs, mask)
	if normalOK && restrictedOK && !writable {
		return nil
	}
	// Writable roots and other per-workload reads always receive explicit per-launch ACEs.
	grantSIDs := []*windows.SID{g.logonSID}
	cleanupSIDs := []*windows.SID{g.logonSID}
	if g.writeCapSID != nil {
		grantSIDs = append(grantSIDs, g.writeCapSID)
		cleanupSIDs = append(cleanupSIDs, g.writeCapSID)
	}
	if g.accountSID != nil {
		// Also remove any legacy account-wide ACE on private workload paths so it
		// cannot become a cross-workload grant after the account SID joins the
		// restricted token's SID list.
		cleanupSIDs = append(cleanupSIDs, g.accountSID)
	}
	if err := windowsGrantACE(canonical, grantSIDs, mask, inherit); err != nil {
		return fmt.Errorf("grant %s access on %s: %w", map[bool]string{true: "read/write", false: "read"}[writable], canonical, err)
	}
	// Verify both the normal account token and the restricted capability token can
	// exercise the intended mask after the DACL update (fail closed otherwise).
	if nOK, _ := windowsDACLAllows(canonical, normalSIDs, mask); !nOK {
		return fmt.Errorf("granted ACL on %s but sandbox account token check still fails", canonical)
	}
	if rOK, _ := windowsDACLAllows(canonical, restrictedSIDs, mask); !rOK {
		return fmt.Errorf("granted ACL on %s but restricted token check still fails", canonical)
	}
	uniqueCleanup := make([]*windows.SID, 0, len(cleanupSIDs))
	for _, sid := range cleanupSIDs {
		if sid == nil {
			continue
		}
		dup := false
		for _, existing := range uniqueCleanup {
			if windows.EqualSid(existing, sid) {
				dup = true
				break
			}
		}
		if !dup {
			uniqueCleanup = append(uniqueCleanup, sid)
		}
	}
	g.cleanups = append(g.cleanups, windowsACLCleanup{path: canonical, sids: uniqueCleanup})
	return nil
}

func (g *windowsGrantContext) cleanup() {
	for i := len(g.cleanups) - 1; i >= 0; i-- {
		g.cleanups[i].run()
	}
	g.cleanups = nil
}
