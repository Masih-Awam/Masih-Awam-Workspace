//go:build windows

package sandboxd

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// WindowsSetupOptions controls native Windows sandbox provisioning.
type WindowsSetupOptions struct {
	Elevated bool
	StateDir string
	// OwnerSID is the original interactive user's SID. Elevated setup must run
	// under that same account so user-scoped DPAPI credentials remain usable
	// by the non-elevated Workspace runtime.
	OwnerSID string
}

// WindowsSandboxSetupCommand is shown to users in CLI/UI guidance.
const WindowsSandboxSetupCommand = "mawam sandbox-setup"

const (
	windowsSandboxSetupTimeout  = 180 * time.Second
	windowsElevationWaitTimeout = windowsSandboxSetupTimeout + 30*time.Second
	windowsProcessStillActive   = 259
)

func windowsAccountLogonWorks(username, password string) bool {
	return verifyWindowsAccountLogon(username, password) == nil
}

func writeProtectedWindowsFile(path string, data []byte, userSID string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp-" + randHex(4)
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := protectWindowsSensitivePath(tmp, userSID, false); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return protectWindowsSensitivePath(path, userSID, false)
}

func protectWindowsSensitivePath(path, userSID string, directory bool) error {
	if userSID == "" {
		return fmt.Errorf("missing owner SID for sensitive path protection")
	}
	flags := "FA"
	inheritance := ""
	if directory {
		inheritance = "OICI"
	}
	sddl := "D:P(A;" + inheritance + ";" + flags + ";;;SY)(A;" + inheritance + ";" + flags + ";;;BA)(A;" + inheritance + ";" + flags + ";;;" + userSID + ")"
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
}

func windowsCreateFirewallRules(ctx context.Context, rules []windowsFirewallRuleSpec) error {
	var sb strings.Builder
	sb.WriteString("$ProgressPreference='SilentlyContinue'\n")
	sb.WriteString("$ErrorActionPreference='Stop'\n")
	sb.WriteString("try {\n")
	for _, r := range rules {
		if !safeWindowsRuleName.MatchString(r.Name) {
			return fmt.Errorf("unsafe firewall rule name %q", r.Name)
		}
		sid := strings.ReplaceAll(r.LocalUserSID, "'", "''")
		name := strings.ReplaceAll(r.Name, "'", "''")
		var addr []string
		for _, a := range r.RemoteAddresses {
			addr = append(addr, "'"+strings.ReplaceAll(a, "'", "''")+"'")
		}
		sb.WriteString("Get-NetFirewallRule -DisplayName '" + name + "' -ErrorAction SilentlyContinue | Remove-NetFirewallRule\n")
		sb.WriteString("New-NetFirewallRule -DisplayName '" + name + "' -Direction " + r.Direction +
			" -Action " + r.Action + " -Profile Any -Protocol Any -RemoteAddress " + strings.Join(addr, ",") +
			" -LocalUser 'O:LSD:(A;;CC;;;" + sid + ")' -Enabled True | Out-Null\n")
	}
	sb.WriteString("} catch { Write-Output ('ERROR: ' + $_.Exception.Message); exit 2 }\n")
	if _, err := runPowerShellScript(ctx, sb.String()); err != nil {
		return fmt.Errorf("configure Windows firewall rules: %w", err)
	}
	return nil
}

// RunWindowsSandboxSetup provisions or repairs the native Windows sandbox.
// It must be executed with administrator approval (UAC) and validates the resulting policy.
func RunWindowsSandboxSetup(ctx context.Context, opts WindowsSetupOptions) error {
	if runtime.GOOS != "windows" {
		return fmt.Errorf("native Windows sandbox setup is only available on Windows")
	}
	procTok := windows.GetCurrentProcessToken()
	if !procTok.IsElevated() {
		return fmt.Errorf("administrator approval is required; run `%s` and approve the Windows UAC prompt", WindowsSandboxSetupCommand)
	}
	currentUserSID := windowsCurrentUserSID()
	if currentUserSID == "" {
		return fmt.Errorf("cannot resolve the current Windows user SID")
	}
	ownerSID := strings.TrimSpace(opts.OwnerSID)
	if ownerSID == "" {
		ownerSID = currentUserSID
	}
	owner, err := windows.StringToSid(ownerSID)
	if err != nil {
		return fmt.Errorf("invalid Windows sandbox setup owner SID: %w", err)
	}
	ownerSID = owner.String()
	if err := validateWindowsSandboxSetupOwnerIdentity(ownerSID, currentUserSID); err != nil {
		return err
	}
	if strings.TrimSpace(opts.StateDir) != "" {
		stateDir, absErr := filepath.Abs(opts.StateDir)
		if absErr != nil {
			return fmt.Errorf("resolve Windows sandbox state directory: %w", absErr)
		}
		if err := os.Setenv("SANDBOX_STATE_DIR", stateDir); err != nil {
			return fmt.Errorf("set Windows sandbox state directory: %w", err)
		}
	}
	root := windowsSandboxRoot()
	if err := os.MkdirAll(root, 0o700); err != nil {
		return fmt.Errorf("create Windows sandbox state directory: %w", err)
	}
	if err := protectWindowsSensitivePath(root, ownerSID, true); err != nil {
		return fmt.Errorf("protect Windows sandbox state directory: %w", err)
	}

	existingMarker, _ := readWindowsSandboxMarker()
	existingCreds, _ := readWindowsSandboxCredentials()

	roleNames := map[string]string{
		roleOffline: windowsSandboxUsernameForRole(roleOffline),
		roleLocal:   windowsSandboxUsernameForRole(roleLocal),
		roleOnline:  windowsSandboxUsernameForRole(roleOnline),
	}
	accounts := map[string]windowsSandboxAccount{}
	credsOut := windowsSandboxCredentials{Version: 1, Accounts: map[string]windowsSandboxCredential{}}
	for _, role := range []string{roleOffline, roleLocal, roleOnline} {
		username := roleNames[role]
		password := ""
		if existingCreds.Accounts != nil {
			if old, ok := existingCreds.Accounts[role]; ok && strings.EqualFold(old.Username, username) {
				if decoded, derr := decodeWindowsPassword(old.Password); derr == nil && windowsAccountLogonWorks(username, decoded) {
					password = decoded
				}
			}
		}
		if password == "" {
			var err error
			password, err = randomWindowsSandboxPassword()
			if err != nil {
				return err
			}
		}
		if err := createOrRefreshWindowsSandboxUser(username, password); err != nil {
			return err
		}
		// If the account existed with a different password, reset it and re-verify logon.
		if !windowsAccountLogonWorks(username, password) {
			if err := resetWindowsSandboxUserPassword(username, password); err != nil {
				return err
			}
		}
		sid, _, _, err := windows.LookupSID("", username)
		if err != nil {
			return fmt.Errorf("resolve created sandbox user %s: %w", username, err)
		}
		accounts[role] = windowsSandboxAccount{Username: username, SID: sid.String()}
		blob, err := dpapiProtect([]byte(password))
		if err != nil {
			return fmt.Errorf("protect sandbox credential: %w", err)
		}
		credsOut.Accounts[role] = windowsSandboxCredential{
			Username: username,
			Password: base64.StdEncoding.EncodeToString(blob),
		}
	}
	readCap := existingMarker.ReadCapabilitySID
	if readCap == "" {
		var err error
		readCap, _, err = newWindowsCapabilitySID()
		if err != nil {
			return err
		}
	}
	if _, err := windows.StringToSid(readCap); err != nil {
		var gerr error
		readCap, _, gerr = newWindowsCapabilitySID()
		if gerr != nil {
			return gerr
		}
	}
	rules := windowsSandboxNetworkPolicyRules(accounts)
	if err := windowsCreateFirewallRules(ctx, rules); err != nil {
		return err
	}
	if err := windowsInstallSandboxWFP(accounts, readCap); err != nil {
		return fmt.Errorf("configure Windows sandbox loopback containment: %w", err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	marker := windowsSandboxMarker{
		Version: 1, SetupVersion: windowsSandboxSetupVersion,
		Accounts: accounts, ReadCapabilitySID: readCap, Rules: rules,
		CreatedAt: now, UpdatedAt: now,
	}
	if existingMarker.CreatedAt != "" {
		marker.CreatedAt = existingMarker.CreatedAt
	}
	credJSON, err := json.MarshalIndent(credsOut, "", "  ")
	if err != nil {
		return err
	}
	if err := writeProtectedWindowsFile(windowsSandboxCredentialsPath(), credJSON, ownerSID); err != nil {
		return fmt.Errorf("write sandbox credentials: %w", err)
	}
	markerJSON, err := json.MarshalIndent(marker, "", "  ")
	if err != nil {
		return err
	}
	if err := writeProtectedWindowsFile(windowsSandboxMarkerPath(), markerJSON, ownerSID); err != nil {
		return fmt.Errorf("write sandbox marker: %w", err)
	}
	invalidateWindowsSandboxCapabilityCache()
	if _, err := verifyWindowsSandboxState(ctx); err != nil {
		return fmt.Errorf("verify provisioned Windows sandbox: %w", err)
	}
	return nil
}

func resetWindowsSandboxUserPassword(username, password string) error {
	netapi := windows.NewLazySystemDLL("netapi32.dll")
	proc := netapi.NewProc("NetUserSetInfo")
	name16, err := windows.UTF16PtrFromString(username)
	if err != nil {
		return err
	}
	pass16, err := windows.UTF16PtrFromString(password)
	if err != nil {
		return err
	}
	type userInfo1003 struct{ Password *uint16 }
	info := userInfo1003{Password: pass16}
	status, _, _ := proc.Call(0, uintptr(unsafe.Pointer(name16)), 1003, uintptr(unsafe.Pointer(&info)), 0)
	runtime.KeepAlive(name16)
	runtime.KeepAlive(pass16)
	runtime.KeepAlive(info)
	if status != 0 {
		return fmt.Errorf("set password for sandbox user %s failed (%d)", username, status)
	}
	return nil
}

// RunWindowsSandboxSetupCLI handles the `mawam sandbox-setup` command, requesting
// administrator elevation through the standard Windows UAC consent dialog when needed.
func RunWindowsSandboxSetupCLI(args []string) error {
	parsed, err := parseWindowsSandboxSetupCLIArgs(args)
	if err != nil {
		return err
	}
	stateDir := strings.TrimSpace(parsed.StateDir)
	if stateDir == "" {
		stateDir = windowsSandboxStateDir()
	}
	stateDir, err = filepath.Abs(stateDir)
	if err != nil {
		return fmt.Errorf("resolve Windows sandbox state directory: %w", err)
	}
	if err := os.Setenv("SANDBOX_STATE_DIR", stateDir); err != nil {
		return fmt.Errorf("set Windows sandbox state directory: %w", err)
	}
	currentUserSID := windowsCurrentUserSID()
	if currentUserSID == "" {
		return errors.New("cannot resolve the current Windows user SID")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if !windows.GetCurrentProcessToken().IsElevated() && !parsed.Elevated {
		fmt.Fprintln(os.Stderr, "Requesting administrator approval to provision the native Windows sandbox...")
		code, err := relaunchElevatedWindowsSetup(ctx, stateDir, currentUserSID)
		if err != nil {
			return err
		}
		if code != 0 {
			return fmt.Errorf("elevated Windows sandbox setup exited with code %d; setup requires UAC consent for the same administrator account as this Windows user (cross-account administrator credentials are not supported)", code)
		}
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("Windows sandbox setup canceled: %w", err)
		}
		// The elevated child verified its own exit path, but readiness must
		// also be proven under the original non-elevated identity that owns
		// the DPAPI credentials and runs Workspace.
		invalidateWindowsSandboxCapabilityCache()
		caps := DetectCapabilities()
		if !caps.StrictReady() {
			reason := caps.BlockedReason
			if reason == "" {
				reason = fmt.Sprintf("active driver %s is not strict-ready", caps.ActiveDriver)
			}
			return fmt.Errorf("elevated Windows sandbox setup completed but readiness verification under the current non-elevated user failed: %s", reason)
		}
		fmt.Println("Native Windows sandbox provisioned and verified.")
		return nil
	}
	setupCtx, cancel := context.WithTimeout(ctx, windowsSandboxSetupTimeout)
	defer cancel()
	ownerSID := strings.TrimSpace(parsed.OwnerSID)
	if ownerSID == "" {
		ownerSID = currentUserSID
	}
	if err := RunWindowsSandboxSetup(setupCtx, WindowsSetupOptions{
		Elevated: parsed.Elevated,
		StateDir: stateDir,
		OwnerSID: ownerSID,
	}); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("Windows sandbox setup canceled: %w", ctx.Err())
		}
		return err
	}
	fmt.Println("Native Windows sandbox provisioned and verified.")
	return nil
}

func waitForElevatedSetupProcess(ctx context.Context, process windows.Handle, timeout time.Duration) (uint32, error) {
	deadline := time.Now().Add(timeout)
	for {
		if err := ctx.Err(); err != nil {
			if termErr := windows.TerminateProcess(process, 1); termErr != nil {
				return 0, fmt.Errorf("elevated Windows sandbox setup wait canceled: %w; elevated setup termination failed: %v", err, termErr)
			}
			return 0, fmt.Errorf("elevated Windows sandbox setup wait canceled: %w; elevated setup was terminated", err)
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			if termErr := windows.TerminateProcess(process, 1); termErr != nil {
				return 0, fmt.Errorf("elevated Windows sandbox setup did not finish within %s; it may still be running (termination failed: %v); wait for it to stop and rerun `%s`", timeout, termErr, WindowsSandboxSetupCommand)
			}
			return 0, fmt.Errorf("elevated Windows sandbox setup did not finish within %s and was terminated; rerun `%s` after setup stops", timeout, WindowsSandboxSetupCommand)
		}
		waitMillis := uint32(500)
		if remaining < 500*time.Millisecond {
			waitMillis = uint32(remaining / time.Millisecond)
			if waitMillis == 0 {
				waitMillis = 1
			}
		}
		event, err := windows.WaitForSingleObject(process, waitMillis)
		if err != nil {
			return 0, fmt.Errorf("wait for elevated Windows sandbox setup: %w", err)
		}
		switch event {
		case windows.WAIT_OBJECT_0:
			var code uint32
			if err := windows.GetExitCodeProcess(process, &code); err != nil {
				return 0, fmt.Errorf("query elevated Windows sandbox setup exit code: %w", err)
			}
			if code == windowsProcessStillActive {
				return 0, fmt.Errorf("elevated Windows sandbox setup signaled completion but still reports STILL_ACTIVE")
			}
			return code, nil
		case uint32(windows.WAIT_TIMEOUT):
			continue
		default:
			return 0, fmt.Errorf("unexpected wait result 0x%X for elevated Windows sandbox setup", event)
		}
	}
}

func relaunchElevatedWindowsSetup(ctx context.Context, stateDir, ownerSID string) (uint32, error) {
	if err := ctx.Err(); err != nil {
		return 1, fmt.Errorf("elevated Windows sandbox setup canceled before approval: %w", err)
	}
	self, err := os.Executable()
	if err != nil {
		return 1, err
	}
	shell32 := windows.NewLazySystemDLL("shell32.dll")
	procShellExecuteEx := shell32.NewProc("ShellExecuteExW")
	file16, err := windows.UTF16PtrFromString(self)
	if err != nil {
		return 1, err
	}
	params, err := windows.UTF16PtrFromString("sandbox-setup --elevated --state-dir " + windows.EscapeArg(stateDir) + " --owner-sid " + windows.EscapeArg(ownerSID))
	if err != nil {
		return 1, err
	}
	verb16, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return 1, err
	}
	type shellExecuteInfo struct {
		cbSize       uint32
		fMask        uint32
		hwnd         uintptr
		lpVerb       *uint16
		lpFile       *uint16
		lpParameters *uint16
		lpDirectory  *uint16
		nShow        int32
		hInstApp     uintptr
		lpIDList     uintptr
		lpClass      *uint16
		hkeyClass    uintptr
		dwHotKey     uint32
		hIcon        uintptr
		hProcess     windows.Handle
	}
	const seeMaskNoCloseProcess = 0x00000040
	const swShowNormal = 1
	info := shellExecuteInfo{
		cbSize: uint32(unsafe.Sizeof(shellExecuteInfo{})), fMask: seeMaskNoCloseProcess,
		lpVerb: verb16, lpFile: file16, lpParameters: params, nShow: swShowNormal,
	}
	r1, _, e1 := procShellExecuteEx.Call(uintptr(unsafe.Pointer(&info)))
	runtime.KeepAlive([]any{file16, params, verb16, info})
	if r1 == 0 {
		if errors.Is(e1, windows.ERROR_CANCELLED) {
			return 1, errors.New("administrator approval was canceled")
		}
		return 1, fmt.Errorf("request administrator approval failed: %w", e1)
	}
	if info.hProcess == 0 {
		return 1, errors.New("administrator approval did not return an elevated setup process handle")
	}
	defer windows.CloseHandle(info.hProcess)
	return waitForElevatedSetupProcess(ctx, info.hProcess, windowsElevationWaitTimeout)
}

// Ensure unused imports remain tied to the platform implementation.
var _ = exec.Command
