//go:build windows

package sandboxd

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	windowsAdvapi32            = windows.NewLazySystemDLL("advapi32.dll")
	windowsProcCreateProcessWL = windowsAdvapi32.NewProc("CreateProcessWithLogonW")
	windowsKernel32            = windows.NewLazySystemDLL("kernel32.dll")
	windowsProcTerminateJob    = windowsKernel32.NewProc("TerminateJobObject")
)

func detectOSCapabilities(requested SandboxDriver) SandboxCapabilities {
	return detectWindowsCapabilities(requested)
}

func applyRlimitsSelf(_ WorkloadLimits) error { return nil }
func applyLandlockSelf(_ shimSpec) error      { return nil }
func applyEgressSocketPolicy() error          { return nil }

func augmentShimSpecForPlatform(spec *shimSpec, opts SandboxOptions, workDir string) error {
	role := roleOffline
	if opts.AllowProvisioningEgress {
		role = roleOnline
	} else if !opts.IsolateNet {
		role = roleLocal
	}
	marker, err := readWindowsSandboxMarker()
	if err != nil {
		return fmt.Errorf("native Windows sandbox is not provisioned; run `%s`: %w", windowsSandboxSetupCommand(), err)
	}
	if marker.Version != 1 || marker.SetupVersion != windowsSandboxSetupVersion {
		return fmt.Errorf("native Windows sandbox setup is incompatible; run `%s` to repair it", windowsSandboxSetupCommand())
	}
	acct, ok := marker.Accounts[role]
	if !ok || acct.Username == "" || acct.SID == "" {
		return fmt.Errorf("native Windows sandbox marker is missing the %s account; run `%s` to repair it", role, windowsSandboxSetupCommand())
	}
	if _, err := windows.StringToSid(marker.ReadCapabilitySID); err != nil {
		return fmt.Errorf("native Windows sandbox read capability SID is invalid: %w", err)
	}
	spec.WindowsAccountRole = role
	spec.WindowsStateDir = windowsSandboxStateDir()
	spec.WindowsReadCapability = marker.ReadCapabilitySID
	if runtime.GOOS == "windows" {
		scratch := SandboxScratchRoot(workDir)
		if workDir != "" {
			spec.WindowsScratchRoot = scratch
		}
		// Map legacy POSIX scratch placeholders passed by existing callers.
		mapPath := func(p string) string {
			if strings.HasPrefix(p, "/sandbox-rw/") {
				return filepath.Join(scratch, strings.TrimPrefix(p, "/sandbox-rw/"))
			}
			if p == "/sandbox-rw" {
				return scratch
			}
			return p
		}
		if spec.TmpDir != "" {
			mapped := mapPath(spec.TmpDir)
			if mapped != spec.TmpDir {
				spec.TmpDir = absOrEmpty(mapped)
				// Update cmd env is handled by callers; this keeps path metadata consistent.
			}
		} else if workDir != "" {
			if opts.ReadOnlyWorkDir {
				spec.TmpDir = absOrEmpty(SandboxScratchDir(workDir, "tmp"))
			} else {
				spec.TmpDir = absOrEmpty(filepath.Join(workDir, ".tmp"))
			}
		}
		for i, q := range spec.QuotaScratchDirs {
			mapped := mapPath(q)
			if mapped != q {
				spec.QuotaScratchDirs[i] = mapped
			}
		}
	}
	return nil
}

func newWindowsCapabilitySID() (string, *windows.SID, error) {
	var parts [4]uint32
	for i := range parts {
		var b [4]byte
		if _, err := rand.Read(b[:]); err != nil {
			return "", nil, err
		}
		v := binary.LittleEndian.Uint32(b[:])
		if v == 0 {
			v = 1
		}
		parts[i] = v
	}
	sidStr := fmt.Sprintf("S-1-5-21-%d-%d-%d-%d", parts[0], parts[1], parts[2], parts[3])
	sid, err := windows.StringToSid(sidStr)
	if err != nil {
		return "", nil, err
	}
	return sidStr, sid, nil
}

func windowsSandboxRoleFromOptions(opts SandboxOptions) string {
	if opts.AllowProvisioningEgress {
		return roleOnline
	}
	if !opts.IsolateNet {
		return roleLocal
	}
	return roleOffline
}

func applyOSSandbox(workDir string, cmd *exec.Cmd, opts SandboxOptions, driver SandboxDriver) (func(), error) {
	if driver != DriverWindows {
		return nil, fmt.Errorf("unexpected Windows sandbox driver %q", driver)
	}
	caps := detectWindowsCapabilities(driver)
	if caps.DegradedMode || !caps.StrictReady() && requireOSSandbox() {
		reason := caps.BlockedReason
		if reason == "" {
			reason = "native Windows sandbox is unavailable"
		}
		return nil, errors.New(reason)
	}
	spec, err := buildShimSpec(workDir, cmd, opts, false)
	if err != nil {
		return nil, err
	}
	marker, err := readWindowsSandboxMarker()
	if err != nil {
		return nil, fmt.Errorf("read Windows sandbox marker: %w", err)
	}
	role := spec.WindowsAccountRole
	if role == "" {
		role = windowsSandboxRoleFromOptions(opts)
	}
	acct, ok := marker.Accounts[role]
	if !ok {
		return nil, fmt.Errorf("Windows sandbox marker has no %s account", role)
	}
	if err := verifyWindowsSandboxAccount(acct.Username, acct.SID); err != nil {
		return nil, err
	}
	writeCapStr, _, err := newWindowsCapabilitySID()
	if err != nil {
		return nil, err
	}
	spec.WindowsWriteCapability = writeCapStr

	// Ensure target environment has the Windows system variables required by runtimes
	// even when callers construct a Unix-style minimal environment.
	if cmd.Env == nil {
		cmd.Env = windowsSystemEnv(nil)
	} else {
		cmd.Env = windowsSystemEnv(cmd.Env)
	}

	fail := func(err error) (func(), error) {
		return nil, err
	}

	canonicalWork, err := canonicalWindowsSandboxPath(workDir)
	if err != nil {
		return fail(err)
	}
	if info, statErr := os.Stat(canonicalWork); statErr != nil || !info.IsDir() {
		return fail(fmt.Errorf("workload directory is not a directory: %s", canonicalWork))
	}
	ensureDir := func(p string) (string, error) {
		if strings.TrimSpace(p) == "" {
			return "", nil
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			return "", err
		}
		if strings.HasPrefix(abs, "/") || strings.HasPrefix(abs, `\`) && len(abs) < 3 {
			return "", fmt.Errorf("invalid Windows scratch path %q", p)
		}
		if err := os.MkdirAll(abs, 0o755); err != nil {
			return "", err
		}
		return abs, nil
	}
	if spec.TmpDir == "" {
		if opts.ReadOnlyWorkDir {
			spec.TmpDir = absOrEmpty(SandboxScratchDir(canonicalWork, "tmp"))
		} else {
			spec.TmpDir = absOrEmpty(filepath.Join(canonicalWork, ".tmp"))
		}
	}
	tmpDir, err := ensureDir(spec.TmpDir)
	if err != nil {
		return fail(fmt.Errorf("prepare sandbox temp directory: %w", err))
	}
	for _, dir := range []string{spec.SocketBindDir, spec.OutputBindDir} {
		if dir == "" {
			continue
		}
		if _, err := ensureDir(dir); err != nil {
			return fail(fmt.Errorf("prepare sandbox bind directory %s: %w", dir, err))
		}
	}
	var quotaDirs []string
	if len(spec.QuotaScratchDirs) > 0 {
		for _, dir := range spec.QuotaScratchDirs {
			if dir == "" {
				continue
			}
			resolved, err := ensureDir(dir)
			if err != nil {
				return fail(fmt.Errorf("prepare sandbox quota directory %s: %w", dir, err))
			}
			quotaDirs = append(quotaDirs, resolved)
		}
	}
	if spec.TmpfsSizeBytes > 0 {
		quotaDirs = append(quotaDirs, tmpDir)
		if spec.WindowsScratchRoot != "" {
			for _, sub := range []string{"home", "go-build", "go-mod", "gopath", "cargo", "cargo-target", "npm"} {
				p := filepath.Join(spec.WindowsScratchRoot, sub)
				if _, err := os.Stat(p); err == nil {
					quotaDirs = append(quotaDirs, p)
				}
			}
		}
	}
	if spec.Target != "" {
		if _, statErr := os.Stat(spec.Target); statErr != nil {
			return fail(fmt.Errorf("target executable unavailable: %w", statErr))
		}
	}
	spec.QuotaScratchDirs = quotaDirs
	spec.WindowsQuotaDirs = uniqueWindowsPaths(quotaDirs)
	spec.WindowsQuotaBytes = spec.TmpfsSizeBytes
	if err := wrapCmdWithShim(cmd, spec); err != nil {
		return fail(err)
	}
	return func() {}, nil
}

// windowsApplySandboxGrants applies ACL grants inside the sandbox shim after the
// suspended runner process has been launched and its per-launch logon SID can be
// read from the runner token. Private workload grants use both the launch logon
// SID and the per-workload write capability SID so no account-wide SID is left on
// private paths; shared toolchain reads use the account SID plus the shared read
// capability SID.
func windowsApplySandboxGrants(spec shimSpec, grant *windowsGrantContext) error {
	canonicalWork, err := canonicalWindowsSandboxPath(spec.WorkDir)
	if err != nil {
		return err
	}
	if spec.TmpDir != "" {
		if err := grant.grantRead(spec.TmpDir, true, false); err != nil {
			return err
		}
	}
	if err := grant.grantRead(canonicalWork, !spec.ReadOnlyWorkDir, false); err != nil {
		return err
	}
	if selfExe, selfErr := os.Executable(); selfErr == nil {
		if absExe, aerr := filepath.Abs(selfExe); aerr == nil {
			if info, serr := os.Stat(absExe); serr == nil && !info.IsDir() {
				if gerr := grant.grantRead(absExe, false, true); gerr != nil {
					if !strings.Contains(strings.ToLower(gerr.Error()), "access is denied") {
						return fmt.Errorf("grant sandbox runner executable read access: %w", gerr)
					}
				}
			}
		}
	}
	if spec.ToolchainDir != "" {
		if _, statErr := os.Stat(spec.ToolchainDir); statErr == nil {
			if err := grant.grantRead(spec.ToolchainDir, false, true); err != nil {
				return err
			}
		}
	}
	for _, extra := range spec.ExtraReadPaths {
		if extra == "" {
			continue
		}
		if _, statErr := os.Stat(extra); statErr != nil {
			continue
		}
		if err := grant.grantRead(extra, false, false); err != nil {
			return fmt.Errorf("grant extra read path: %w", err)
		}
	}
	for _, dir := range []string{spec.SocketBindDir, spec.OutputBindDir} {
		if dir == "" {
			continue
		}
		if err := grant.grantRead(dir, true, false); err != nil {
			return err
		}
	}
	for _, dir := range spec.QuotaScratchDirs {
		if dir == "" {
			continue
		}
		if err := grant.grantRead(dir, true, false); err != nil {
			return err
		}
	}
	if spec.TmpfsSizeBytes > 0 && spec.WindowsScratchRoot != "" {
		for _, sub := range []string{"home", "go-build", "go-mod", "gopath", "cargo", "cargo-target", "npm"} {
			p := filepath.Join(spec.WindowsScratchRoot, sub)
			if _, err := os.Stat(p); err == nil {
				_ = grant.grantRead(p, true, false)
			}
		}
	}
	if spec.Target != "" {
		targetDir := filepath.Dir(spec.Target)
		if !windowsPathContains(canonicalWork, spec.Target) && targetDir != "" {
			if _, err := os.Stat(targetDir); err == nil {
				if grantErr := grant.grantRead(targetDir, false, false); grantErr != nil {
					if caps := detectWindowsCapabilities(DriverWindows); !caps.DegradedMode {
						if _, statErr := os.Stat(spec.Target); statErr != nil {
							return fmt.Errorf("target executable unavailable: %w", statErr)
						}
					}
				}
			}
		}
	}
	return nil
}

func uniqueWindowsPaths(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, p := range in {
		if p == "" {
			continue
		}
		clean := filepath.Clean(p)
		key := strings.ToLower(clean)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, clean)
	}
	return out
}

func windowsAccountSnapshot(role string) (windowsSandboxAccount, string, error) {
	var acct windowsSandboxAccount
	marker, err := readWindowsSandboxMarker()
	if err != nil {
		return acct, "", err
	}
	acct, ok := marker.Accounts[role]
	if !ok {
		return acct, "", fmt.Errorf("Windows sandbox marker has no %s account", role)
	}
	creds, err := readWindowsSandboxCredentials()
	if err != nil {
		return acct, "", err
	}
	cred, ok := creds.Accounts[role]
	if !ok || !strings.EqualFold(cred.Username, acct.Username) {
		return acct, "", fmt.Errorf("Windows sandbox credentials do not match %s account", role)
	}
	pw, err := decodeWindowsPassword(cred.Password)
	if err != nil || pw == "" {
		return acct, "", fmt.Errorf("Windows sandbox password for %s could not be decrypted", acct.Username)
	}
	return acct, pw, nil
}

func createProcessWithLogon(user, domain, password, exe, cmdLine string, envBlock []uint16, si *windows.StartupInfo, flags uint32) (*windows.ProcessInformation, error) {
	user16, err := windows.UTF16PtrFromString(user)
	if err != nil {
		return nil, err
	}
	domain16, err := windows.UTF16PtrFromString(domain)
	if err != nil {
		return nil, err
	}
	pass16, err := windows.UTF16PtrFromString(password)
	if err != nil {
		return nil, err
	}
	exe16, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return nil, err
	}
	cmd16, err := windows.UTF16PtrFromString(cmdLine)
	if err != nil {
		return nil, err
	}
	var envPtr *uint16
	if len(envBlock) > 0 {
		envPtr = &envBlock[0]
	}
	sysRoot := strings.TrimSpace(os.Getenv("SystemRoot"))
	if sysRoot == "" {
		sysRoot = `C:\Windows`
	}
	currentDir16, err := windows.UTF16PtrFromString(filepath.Join(sysRoot, "System32"))
	if err != nil {
		return nil, err
	}
	pi := new(windows.ProcessInformation)
	const createProcessWithLogonLogonWithProfile = 0x00000001
	r1, _, e1 := windowsProcCreateProcessWL.Call(
		uintptr(unsafe.Pointer(user16)), uintptr(unsafe.Pointer(domain16)), uintptr(unsafe.Pointer(pass16)),
		createProcessWithLogonLogonWithProfile,
		uintptr(unsafe.Pointer(exe16)), uintptr(unsafe.Pointer(cmd16)),
		uintptr(flags), uintptr(unsafe.Pointer(envPtr)), uintptr(unsafe.Pointer(currentDir16)),
		uintptr(unsafe.Pointer(si)), uintptr(unsafe.Pointer(pi)))
	runtime.KeepAlive([]any{user16, domain16, pass16, exe16, cmd16, currentDir16, envBlock, si})
	if r1 == 0 {
		return nil, e1
	}
	return pi, nil
}

func execSandboxTarget(spec shimSpec) error {
	role := spec.WindowsAccountRole
	if role == "" {
		return errors.New("Windows sandbox specification has no account role")
	}
	if spec.WindowsStateDir != "" {
		// The shim resolves state from the explicit field supplied by the parent process.
		_ = os.Setenv("SANDBOX_STATE_DIR", spec.WindowsStateDir)
	}
	acct, password, err := windowsAccountSnapshot(role)
	if err != nil {
		return err
	}
	marker, err := readWindowsSandboxMarker()
	if err != nil {
		return err
	}
	markerAcct, ok := marker.Accounts[role]
	if !ok || strings.TrimSpace(markerAcct.SID) == "" {
		return fmt.Errorf("Windows sandbox marker has no %s account for ACL grants", role)
	}
	accountSID, err := windows.StringToSid(markerAcct.SID)
	if err != nil {
		return fmt.Errorf("invalid sandbox account SID: %w", err)
	}
	readCap := spec.WindowsReadCapability
	if readCap == "" {
		readCap = marker.ReadCapabilitySID
	}
	readCapSID, err := windows.StringToSid(readCap)
	if err != nil {
		return fmt.Errorf("invalid sandbox read capability SID: %w", err)
	}
	writeCapSID, err := windows.StringToSid(spec.WindowsWriteCapability)
	if err != nil {
		return fmt.Errorf("invalid sandbox write capability SID: %w", err)
	}
	runnerSpec := windowsRunnerSpec{
		Target: spec.Target, Args: append([]string(nil), spec.Args...), WorkDir: spec.WorkDir,
		Role: role, WriteCapability: spec.WindowsWriteCapability, ReadCapability: readCap,
		Limits: spec.Limits,
	}
	encoded, err := encodeRunnerSpec(runnerSpec)
	if err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	runnerEnv := make([]string, 0, len(os.Environ())+1)
	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, sandboxShimEnv+"=") || strings.HasPrefix(entry, windowsRunnerSpecEnv+"=") {
			continue
		}
		runnerEnv = append(runnerEnv, entry)
	}
	runnerEnv = append(windowsSystemEnv(runnerEnv), windowsRunnerSpecEnv+"="+encoded)
	envBlock, _, err := buildWindowsEnvBlock(runnerEnv)
	if err != nil {
		return err
	}
	stdio, _, err := windowsInheritableStdHandles()
	if err != nil {
		return err
	}
	si := &windows.StartupInfo{}
	si.Cb = uint32(unsafe.Sizeof(*si))
	si.Flags = windowsStartFUseStdHandles
	si.StdInput, si.StdOutput, si.StdErr = stdio[0], stdio[1], stdio[2]

	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(job)
	var jinfo windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	jinfo.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&jinfo)), uint32(unsafe.Sizeof(jinfo))); err != nil {
		return err
	}
	// The runner binary itself must be readable by the sandbox account before
	// CreateProcessWithLogonW can launch it. This shared read grant needs no
	// per-launch logon SID and is intentionally persistent for the toolchain state.
	preGrant := &windowsGrantContext{accountSID: accountSID, readCapSID: readCapSID}
	if absSelf, aerr := filepath.Abs(self); aerr == nil {
		if info, serr := os.Stat(absSelf); serr == nil && !info.IsDir() {
			if gerr := preGrant.grantRead(absSelf, false, true); gerr != nil && !strings.Contains(strings.ToLower(gerr.Error()), "access is denied") {
				return fmt.Errorf("grant sandbox runner executable read access: %w", gerr)
			}
		}
	}
	cmdLine := windows.EscapeArg(self) + " " + windowsRunnerArg
	flags := uint32(windowsCreateUnicodeEnv | windowsCreateNoWindow | windowsCreateSuspended)
	pi, err := createProcessWithLogon(acct.Username, ".", password, self, cmdLine, envBlock, si, flags)
	if err != nil {
		return fmt.Errorf("launch sandbox runner as %s: %w", acct.Username, err)
	}
	cleanupSuspended := func() {
		_ = windows.TerminateProcess(pi.Process, 126)
		windows.CloseHandle(pi.Thread)
		windows.CloseHandle(pi.Process)
	}
	if err := windows.AssignProcessToJobObject(job, pi.Process); err != nil {
		cleanupSuspended()
		return fmt.Errorf("contain sandbox runner in job: %w", err)
	}
	// The runner was created suspended, so its logon token already exists. Use
	// the per-launch logon SID (and the per-workload write capability SID) for
	// private workload ACLs, keeping the account-wide SID for shared reads only.
	var runnerToken windows.Token
	if err := windows.OpenProcessToken(pi.Process, windows.TOKEN_QUERY, &runnerToken); err != nil {
		cleanupSuspended()
		return fmt.Errorf("open sandbox runner token: %w", err)
	}
	groups, groupsErr := runnerToken.GetTokenGroups()
	userInfo, userErr := runnerToken.GetTokenUser()
	runnerToken.Close()
	if groupsErr != nil || userErr != nil {
		cleanupSuspended()
		return fmt.Errorf("read sandbox runner token identity: groups=%v user=%v", groupsErr, userErr)
	}
	if !windows.EqualSid(userInfo.User.Sid, accountSID) {
		cleanupSuspended()
		return fmt.Errorf("sandbox runner token user does not match the %s sandbox account", role)
	}
	logonSID := findLogonSID(groups)
	if logonSID == nil {
		cleanupSuspended()
		return errors.New("sandbox runner token has no logon SID")
	}
	grant := &windowsGrantContext{
		accountSID:  accountSID,
		logonSID:    logonSID,
		readCapSID:  readCapSID,
		writeCapSID: writeCapSID,
	}
	if err := windowsApplySandboxGrants(spec, grant); err != nil {
		grant.cleanup()
		cleanupSuspended()
		return fmt.Errorf("apply sandbox ACL grants: %w", err)
	}
	defer grant.cleanup()
	if _, err := windows.ResumeThread(pi.Thread); err != nil {
		cleanupSuspended()
		return fmt.Errorf("resume sandbox runner: %w", err)
	}
	windows.CloseHandle(pi.Thread)

	quotaBytes := spec.WindowsQuotaBytes
	quotaDirs := append([]string(nil), spec.WindowsQuotaDirs...)
	done := make(chan struct{})
	quotaExceeded := make(chan struct{}, 1)
	var quotaWG sync.WaitGroup
	if quotaBytes > 0 && len(quotaDirs) > 0 {
		quotaWG.Add(1)
		go func() {
			defer quotaWG.Done()
			ticker := time.NewTicker(100 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-done:
					return
				case <-ticker.C:
					used, _ := windowsDirectoryUsage(quotaDirs, quotaBytes)
					if used > quotaBytes {
						select {
						case quotaExceeded <- struct{}{}:
						default:
						}
						_, _, _ = windowsProcTerminateJob.Call(uintptr(job), 1)
						return
					}
				}
			}
		}()
	}
	_, _ = windows.WaitForSingleObject(pi.Process, windows.INFINITE)
	close(done)
	quotaWG.Wait()
	var exitCode uint32
	_ = windows.GetExitCodeProcess(pi.Process, &exitCode)
	windows.CloseHandle(pi.Process)

	exceeded := false
	select {
	case <-quotaExceeded:
		exceeded = true
	default:
	}
	if quotaBytes > 0 && len(quotaDirs) > 0 {
		if used, _ := windowsDirectoryUsage(quotaDirs, quotaBytes); used > quotaBytes {
			exceeded = true
		}
	}
	if exceeded {
		msg := fmt.Sprintf("mawam sandbox: storage quota exceeded (%d bytes limit)\n", quotaBytes)
		var written uint32
		_ = windows.WriteFile(stdio[2], []byte(msg), &written, nil)
		return &sandboxExitError{code: 1}
	}
	code := int(int32(exitCode))
	if code != 0 {
		return &sandboxExitError{code: code}
	}
	return nil
}

func windowsDirectoryUsage(dirs []string, stopAt int64) (int64, error) {
	var total int64
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if path != dir {
					if attrs, aerr := windows.GetFileAttributes(windows.StringToUTF16Ptr(path)); aerr == nil && attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
						return filepath.SkipDir
					}
				}
				return nil
			}
			if attrs, aerr := windows.GetFileAttributes(windows.StringToUTF16Ptr(path)); aerr == nil && attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
				return nil
			}
			if info, ierr := d.Info(); ierr == nil {
				total += info.Size()
			}
			if stopAt > 0 && total > stopAt {
				return filepath.SkipAll
			}
			return nil
		})
		if stopAt > 0 && total > stopAt {
			return total, nil
		}
	}
	return total, nil
}

// Keep context import anchored for future timeout extensions.
var _ = context.Background
