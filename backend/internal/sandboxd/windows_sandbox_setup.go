//go:build windows

package sandboxd

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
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
}

// WindowsSandboxSetupCommand is shown to users in CLI/UI guidance.
const WindowsSandboxSetupCommand = "mawam sandbox-setup"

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
	if strings.TrimSpace(opts.StateDir) != "" {
		_ = os.Setenv("SANDBOX_STATE_DIR", opts.StateDir)
	}
	userSID := windowsCurrentUserSID()
	if userSID == "" {
		return fmt.Errorf("cannot resolve the current Windows user SID")
	}
	root := windowsSandboxRoot()
	if err := os.MkdirAll(root, 0o700); err != nil {
		return fmt.Errorf("create Windows sandbox state directory: %w", err)
	}
	_ = protectWindowsSensitivePath(root, userSID, true)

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
	if err := writeProtectedWindowsFile(windowsSandboxCredentialsPath(), credJSON, userSID); err != nil {
		return fmt.Errorf("write sandbox credentials: %w", err)
	}
	markerJSON, err := json.MarshalIndent(marker, "", "  ")
	if err != nil {
		return err
	}
	if err := writeProtectedWindowsFile(windowsSandboxMarkerPath(), markerJSON, userSID); err != nil {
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
	elevated := false
	stateDir := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--elevated":
			elevated = true
		case "--state-dir":
			if i+1 < len(args) {
				stateDir = args[i+1]
				i++
			}
		}
	}
	if stateDir == "" {
		stateDir = windowsSandboxStateDir()
	}
	if !windows.GetCurrentProcessToken().IsElevated() && !elevated {
		fmt.Fprintln(os.Stderr, "Requesting administrator approval to provision the native Windows sandbox...")
		code, err := relaunchElevatedWindowsSetup(stateDir)
		if err != nil {
			return err
		}
		if code != 0 {
			return fmt.Errorf("elevated Windows sandbox setup exited with code %d", code)
		}
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	if err := RunWindowsSandboxSetup(ctx, WindowsSetupOptions{Elevated: elevated, StateDir: stateDir}); err != nil {
		return err
	}
	fmt.Println("Native Windows sandbox provisioned and verified.")
	return nil
}

func relaunchElevatedWindowsSetup(stateDir string) (uint32, error) {
	self, err := os.Executable()
	if err != nil {
		return 1, err
	}
	shell32 := windows.NewLazySystemDLL("shell32.dll")
	procShellExecuteEx := shell32.NewProc("ShellExecuteExW")
	file16, _ := windows.UTF16PtrFromString(self)
	params, _ := windows.UTF16PtrFromString("sandbox-setup --elevated --state-dir " + windows.EscapeArg(stateDir))
	verb16, _ := windows.UTF16PtrFromString("runas")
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
		return 1, fmt.Errorf("request administrator approval failed: %w", e1)
	}
	if info.hProcess != 0 {
		_, _ = windows.WaitForSingleObject(info.hProcess, 55000)
		var code uint32
		_ = windows.GetExitCodeProcess(info.hProcess, &code)
		_ = windows.CloseHandle(info.hProcess)
		return code, nil
	}
	return 0, nil
}

func windowsEscapeArg(s string) string {
	if s == "" {
		return `""`
	}
	if !strings.ContainsAny(s, " \t\"") {
		return s
	}
	return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
}

// Ensure unused imports remain tied to the platform implementation.
var _ = exec.Command
