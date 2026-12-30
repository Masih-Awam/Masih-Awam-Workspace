//go:build windows

package sandboxd

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	windowsRunnerSpecEnv = "MAWAM_WINDOWS_RUNNER_SPEC"

	windowsCreateSuspended     = 0x00000004
	windowsCreateUnicodeEnv    = 0x00000400
	windowsExtendedStartupInfo = 0x00080000
	windowsCreateNoWindow      = 0x08000000
	windowsStartFUseStdHandles = 0x00000100
	windowsDisableMaxPrivilege = 0x00000001
	windowsLuaToken            = 0x00000004
	windowsSeGroupLogonID      = 0xC0000000
)

type windowsRunnerSpec struct {
	Target          string         `json:"target"`
	Args            []string       `json:"args"`
	WorkDir         string         `json:"workDir"`
	Role            string         `json:"role"`
	WriteCapability string         `json:"writeCapabilitySid"`
	ReadCapability  string         `json:"readCapabilitySid"`
	Limits          WorkloadLimits `json:"limits"`
	RunKey          string         `json:"runKey,omitempty"`
}

func encodeRunnerSpec(spec windowsRunnerSpec) (string, error) {
	raw, err := json.Marshal(spec)
	if err != nil {
		return "", err
	}
	if len(raw) > 24*1024 {
		return "", fmt.Errorf("Windows sandbox specification is too large (%d bytes)", len(raw))
	}
	return base64.StdEncoding.EncodeToString(raw), nil
}

func decodeRunnerSpec(encoded string) (windowsRunnerSpec, error) {
	var spec windowsRunnerSpec
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return spec, err
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		return spec, err
	}
	if spec.Target == "" || !filepath.IsAbs(spec.Target) {
		return spec, errors.New("invalid runner target")
	}
	if spec.WorkDir == "" || !filepath.IsAbs(spec.WorkDir) {
		return spec, errors.New("invalid runner working directory")
	}
	if spec.WriteCapability == "" || spec.ReadCapability == "" {
		return spec, errors.New("missing sandbox capability SID")
	}
	return spec, nil
}

func buildWindowsEnvBlock(env []string) ([]uint16, []string, error) {
	type kv struct{ key, val string }
	seen := map[string]bool{}
	entries := make([]kv, 0, len(env))
	for _, entry := range env {
		idx := strings.IndexByte(entry, '=')
		if idx <= 0 {
			continue
		}
		key := entry[:idx]
		if strings.ContainsRune(entry, 0) || strings.ContainsRune(key, 0) {
			continue
		}
		upper := strings.ToUpper(key)
		if seen[upper] {
			// Case-insensitive duplicates: last value wins, like Windows.
			for i := range entries {
				if strings.ToUpper(entries[i].key) == upper {
					entries[i].val = entry[idx+1:]
					break
				}
			}
			continue
		}
		seen[upper] = true
		entries = append(entries, kv{key: key, val: entry[idx+1:]})
	}
	sort.Slice(entries, func(i, j int) bool {
		ui, uj := strings.ToUpper(entries[i].key), strings.ToUpper(entries[j].key)
		if ui == uj {
			return entries[i].key < entries[j].key
		}
		return ui < uj
	})
	normalized := make([]string, 0, len(entries))
	block := make([]uint16, 0, 1024)
	for _, e := range entries {
		line := e.key + "=" + e.val
		normalized = append(normalized, line)
		u := windows.StringToUTF16(line)
		block = append(block, u...)
	}
	block = append(block, 0)
	return block, normalized, nil
}

func windowsCommandLine(target string, args []string) string {
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, windows.EscapeArg(target))
	for _, a := range args {
		parts = append(parts, windows.EscapeArg(a))
	}
	return strings.Join(parts, " ")
}

func windowsHandleForStd(id uint32) (windows.Handle, error) {
	h, err := windows.GetStdHandle(id)
	if err == nil && h != 0 && h != windows.InvalidHandle {
		return h, nil
	}
	// Create an inheritable NUL handle directly so no Go finalizer can close it
	// before the child process starts.
	name, err := windows.UTF16PtrFromString("NUL")
	if err != nil {
		return 0, err
	}
	nul, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return 0, err
	}
	return nul, nil
}

func windowsInheritableStdHandles() ([3]windows.Handle, []windows.Handle, error) {
	var hs [3]windows.Handle
	var unique []windows.Handle
	ids := []uint32{windows.STD_INPUT_HANDLE, windows.STD_OUTPUT_HANDLE, windows.STD_ERROR_HANDLE}
	for i, id := range ids {
		h, err := windowsHandleForStd(id)
		if err != nil {
			return hs, nil, err
		}
		if err := windows.SetHandleInformation(h, windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT); err != nil {
			return hs, nil, err
		}
		hs[i] = h
		dup := false
		for _, u := range unique {
			if u == h {
				dup = true
				break
			}
		}
		if !dup {
			unique = append(unique, h)
		}
	}
	return hs, unique, nil
}

func findLogonSID(groups *windows.Tokengroups) *windows.SID {
	if groups == nil {
		return nil
	}
	for _, g := range groups.AllGroups() {
		if g.Attributes&windowsSeGroupLogonID == windowsSeGroupLogonID {
			return g.Sid
		}
	}
	return nil
}

func createWindowsRestrictedToken(spec windowsRunnerSpec) (windows.Token, error) {
	var base windows.Token
	access := uint32(windows.TOKEN_DUPLICATE | windows.TOKEN_QUERY | windows.TOKEN_ASSIGN_PRIMARY |
		windows.TOKEN_ADJUST_DEFAULT | windows.TOKEN_ADJUST_SESSIONID | windows.TOKEN_ADJUST_PRIVILEGES)
	if err := windows.OpenProcessToken(windows.CurrentProcess(), access, &base); err != nil {
		return 0, fmt.Errorf("OpenProcessToken: %w", err)
	}
	defer base.Close()
	groups, err := base.GetTokenGroups()
	if err != nil {
		return 0, fmt.Errorf("GetTokenGroups: %w", err)
	}
	logonSID := findLogonSID(groups)
	if logonSID == nil {
		return 0, errors.New("sandbox account token has no logon SID")
	}
	writeCap, err := windows.StringToSid(spec.WriteCapability)
	if err != nil {
		return 0, fmt.Errorf("invalid write capability SID: %w", err)
	}
	readCap, err := windows.StringToSid(spec.ReadCapability)
	if err != nil {
		return 0, fmt.Errorf("invalid read capability SID: %w", err)
	}
	usersSID, err := windows.CreateWellKnownSid(windows.WinBuiltinUsersSid)
	if err != nil {
		return 0, err
	}
	authSID, err := windows.CreateWellKnownSid(windows.WinAuthenticatedUserSid)
	if err != nil {
		return 0, err
	}
	everyoneSID, err := windows.CreateWellKnownSid(windows.WinWorldSid)
	if err != nil {
		return 0, err
	}
	all := []*windows.SID{writeCap, readCap, logonSID, usersSID, authSID, everyoneSID}
	seen := map[string]bool{}
	restrict := make([]windows.SIDAndAttributes, 0, len(all))
	for _, sid := range all {
		if sid == nil {
			continue
		}
		key := sid.String()
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		restrict = append(restrict, windows.SIDAndAttributes{Sid: sid, Attributes: 0})
	}
	if len(restrict) == 0 {
		return 0, errors.New("no restricted SIDs configured")
	}
	advapi := windows.NewLazySystemDLL("advapi32.dll")
	procCreateRestrictedToken := advapi.NewProc("CreateRestrictedToken")
	var newToken windows.Token
	flags := uint32(windowsDisableMaxPrivilege | windowsLuaToken)
	r1, _, e1 := procCreateRestrictedToken.Call(
		uintptr(base), uintptr(flags),
		0, 0,
		0, 0,
		uintptr(len(restrict)), uintptr(unsafe.Pointer(&restrict[0])),
		uintptr(unsafe.Pointer(&newToken)))
	runtime.KeepAlive(restrict)
	runtime.KeepAlive(all)
	if r1 == 0 {
		return 0, fmt.Errorf("CreateRestrictedToken: %w", e1)
	}
	if err := setWindowsTokenDefaultDACL(newToken, logonSID); err != nil {
		newToken.Close()
		return 0, err
	}
	if err := setWindowsTokenOwner(newToken, logonSID); err != nil {
		newToken.Close()
		return 0, err
	}
	if err := enableWindowsTokenPrivilege(newToken, "SeChangeNotifyPrivilege"); err != nil {
		newToken.Close()
		return 0, err
	}
	if restricted, err := windowsTokenIsRestricted(newToken); err != nil || !restricted {
		newToken.Close()
		return 0, fmt.Errorf("restricted token verification failed (restricted=%v err=%v)", restricted, err)
	}
	return newToken, nil
}

func setWindowsTokenDefaultDACL(token windows.Token, logonSID *windows.SID) error {
	ownerRights, err := windows.StringToSid("S-1-3-4")
	if err != nil {
		return err
	}
	entries := []windows.EXPLICIT_ACCESS{
		{
			AccessPermissions: windows.GENERIC_ALL,
			AccessMode:        windows.GRANT_ACCESS,
			Trustee: windows.TRUSTEE{
				TrusteeForm: windows.TRUSTEE_IS_SID, TrusteeType: windows.TRUSTEE_IS_UNKNOWN,
				TrusteeValue: windows.TrusteeValueFromSID(logonSID),
			},
		},
		{
			AccessPermissions: windows.READ_CONTROL,
			AccessMode:        windows.GRANT_ACCESS,
			Trustee: windows.TRUSTEE{
				TrusteeForm: windows.TRUSTEE_IS_SID, TrusteeType: windows.TRUSTEE_IS_UNKNOWN,
				TrusteeValue: windows.TrusteeValueFromSID(ownerRights),
			},
		},
	}
	acl, err := windows.ACLFromEntries(entries, nil)
	if err != nil {
		return fmt.Errorf("build default DACL: %w", err)
	}
	type tokenDefaultDACL struct{ DefaultDacl *windows.ACL }
	info := tokenDefaultDACL{DefaultDacl: acl}
	if err := windows.SetTokenInformation(token, windows.TokenDefaultDacl, (*byte)(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		return fmt.Errorf("SetTokenInformation(TokenDefaultDacl): %w", err)
	}
	runtime.KeepAlive(acl)
	runtime.KeepAlive(entries)
	runtime.KeepAlive(logonSID)
	return nil
}

func setWindowsTokenOwner(token windows.Token, logonSID *windows.SID) error {
	type tokenOwner struct{ Owner *windows.SID }
	info := tokenOwner{Owner: logonSID}
	if err := windows.SetTokenInformation(token, windows.TokenOwner, (*byte)(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		return fmt.Errorf("SetTokenInformation(TokenOwner): %w", err)
	}
	runtime.KeepAlive(logonSID)
	return nil
}

func enableWindowsTokenPrivilege(token windows.Token, name string) error {
	name16, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	var luid windows.LUID
	if err := windows.LookupPrivilegeValue(nil, name16, &luid); err != nil {
		return err
	}
	tp := windows.Tokenprivileges{PrivilegeCount: 1}
	tp.Privileges[0].Luid = luid
	tp.Privileges[0].Attributes = windows.SE_PRIVILEGE_ENABLED
	if err := windows.AdjustTokenPrivileges(token, false, &tp, 0, nil, nil); err != nil {
		return err
	}
	return nil
}

func configureWindowsJob(job windows.Handle, lim WorkloadLimits) error {
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	flags := uint32(windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE)
	info.BasicLimitInformation.LimitFlags = flags
	if lim.MemoryMB > 0 {
		info.BasicLimitInformation.LimitFlags |= windows.JOB_OBJECT_LIMIT_JOB_MEMORY
		info.JobMemoryLimit = uintptr(uint64(lim.MemoryMB) * 1024 * 1024)
	}
	if lim.CPUSeconds > 0 {
		info.BasicLimitInformation.LimitFlags |= windows.JOB_OBJECT_LIMIT_JOB_TIME
		info.BasicLimitInformation.PerJobUserTimeLimit = int64(lim.CPUSeconds) * 10_000_000
	}
	if lim.MaxProcs > 0 {
		info.BasicLimitInformation.LimitFlags |= windows.JOB_OBJECT_LIMIT_ACTIVE_PROCESS
		info.BasicLimitInformation.ActiveProcessLimit = uint32(lim.MaxProcs)
	}
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		return err
	}
	return nil
}

func runWindowsSandboxRunnerMain() int {
	encoded := os.Getenv(windowsRunnerSpecEnv)
	_ = os.Unsetenv(windowsRunnerSpecEnv)
	_ = os.Unsetenv(sandboxShimEnv)
	if encoded == "" {
		fmt.Fprintln(os.Stderr, "mawam sandbox runner: missing specification")
		return 126
	}
	spec, err := decodeRunnerSpec(encoded)
	if err != nil {
		fmt.Fprintf(os.Stderr, "mawam sandbox runner: %v\n", err)
		return 126
	}
	code, err := runWindowsSandboxChild(spec)
	if err != nil {
		fmt.Fprintf(os.Stderr, "mawam sandbox runner: %v\n", err)
		return 126
	}
	return code
}

func runWindowsSandboxChild(spec windowsRunnerSpec) (int, error) {
	token, err := createWindowsRestrictedToken(spec)
	if err != nil {
		return 126, err
	}
	defer token.Close()

	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 126, fmt.Errorf("CreateJobObject: %w", err)
	}
	defer windows.CloseHandle(job)
	if err := configureWindowsJob(job, spec.Limits); err != nil {
		return 126, fmt.Errorf("configure job object: %w", err)
	}

	stdio, uniqueHandles, err := windowsInheritableStdHandles()
	if err != nil {
		return 126, err
	}
	attrList, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return 126, err
	}
	defer attrList.Delete()
	if err := attrList.Update(windows.PROC_THREAD_ATTRIBUTE_HANDLE_LIST, unsafe.Pointer(&uniqueHandles[0]), uintptr(len(uniqueHandles))*unsafe.Sizeof(uniqueHandles[0])); err != nil {
		return 126, fmt.Errorf("update handle list: %w", err)
	}
	si := &windows.StartupInfoEx{}
	si.Cb = uint32(unsafe.Sizeof(*si))
	si.Flags = windowsStartFUseStdHandles
	si.StdInput, si.StdOutput, si.StdErr = stdio[0], stdio[1], stdio[2]
	si.ProcThreadAttributeList = attrList.List()

	env := windowsSystemEnv(os.Environ())
	envBlock, _, err := buildWindowsEnvBlock(env)
	if err != nil {
		return 126, err
	}
	target16, err := windows.UTF16PtrFromString(spec.Target)
	if err != nil {
		return 126, err
	}
	argTail := spec.Args
	if len(argTail) > 0 {
		// buildShimSpec uses the Unix-style argv slice where argv[0] is the program path.
		argTail = argTail[1:]
	}
	cmdLine := windowsCommandLine(spec.Target, argTail)
	cmd16, err := windows.UTF16PtrFromString(cmdLine)
	if err != nil {
		return 126, err
	}
	cwd16, err := windows.UTF16PtrFromString(spec.WorkDir)
	if err != nil {
		return 126, err
	}
	pi := new(windows.ProcessInformation)
	flags := uint32(windowsCreateUnicodeEnv | windowsExtendedStartupInfo | windowsCreateNoWindow | windowsCreateSuspended)
	err = windows.CreateProcessAsUser(token, target16, cmd16, nil, nil, true, flags, &envBlock[0], cwd16, &si.StartupInfo, pi)
	runtime.KeepAlive(envBlock)
	runtime.KeepAlive(env)
	runtime.KeepAlive(uniqueHandles)
	runtime.KeepAlive(spec)
	if err != nil {
		return 126, fmt.Errorf("CreateProcessAsUser: %w", err)
	}
	if err := windows.AssignProcessToJobObject(job, pi.Process); err != nil {
		_ = windows.TerminateProcess(pi.Process, 126)
		windows.CloseHandle(pi.Thread)
		windows.CloseHandle(pi.Process)
		return 126, fmt.Errorf("AssignProcessToJobObject: %w", err)
	}
	if _, err := windows.ResumeThread(pi.Thread); err != nil {
		_ = windows.TerminateProcess(pi.Process, 126)
		windows.CloseHandle(pi.Thread)
		windows.CloseHandle(pi.Process)
		return 126, fmt.Errorf("ResumeThread: %w", err)
	}
	windows.CloseHandle(pi.Thread)
	_, _ = windows.WaitForSingleObject(pi.Process, windows.INFINITE)
	var exitCode uint32
	if err := windows.GetExitCodeProcess(pi.Process, &exitCode); err != nil {
		windows.CloseHandle(pi.Process)
		return 126, fmt.Errorf("GetExitCodeProcess: %w", err)
	}
	// A process exit code is a DWORD; preserve it modulo the Go int range.
	windows.CloseHandle(pi.Process)
	_ = syscall.Getpid
	return int(int32(exitCode)), nil
}

func windowsTokenIsRestricted(token windows.Token) (bool, error) {
	advapi := windows.NewLazySystemDLL("advapi32.dll")
	proc := advapi.NewProc("IsTokenRestricted")
	r1, _, e1 := proc.Call(uintptr(token))
	if r1 == 0 {
		return false, e1
	}
	return true, nil
}
