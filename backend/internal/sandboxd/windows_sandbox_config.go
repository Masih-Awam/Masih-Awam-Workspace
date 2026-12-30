//go:build windows

package sandboxd

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
)

const (
	windowsSandboxSetupVersion = 1
	windowsSandboxDirName      = "windows-sandbox"
	windowsSandboxGroup        = "MawamSandboxUsers"

	roleOffline = "offline"
	roleLocal   = "local"
	roleOnline  = "online"

	minWindowsBuild = 17763 // Windows 10 1809 (AF_UNIX + modern Job Objects)
)

var (
	// Test-only hook for unit/integration tests on hosts with pre-provisioned accounts.
	// Production code never sets this and still validates every account and firewall rule.
	windowsSandboxTestAllowMarkerRuleOverride func(*windowsSandboxMarker) error
)

type windowsSandboxAccount struct {
	Username string `json:"username"`
	SID      string `json:"sid"`
}

type windowsFirewallRuleSpec struct {
	ID              string   `json:"id"` // logical policy rule key
	Name            string   `json:"name"`
	Direction       string   `json:"direction"` // Outbound | Inbound
	Action          string   `json:"action"`    // Block
	RemoteAddresses []string `json:"remoteAddresses"`
	LocalUserSID    string   `json:"localUserSid"`
	Protocol        string   `json:"protocol"`
}

type windowsSandboxMarker struct {
	Version           int                              `json:"version"`
	SetupVersion      int                              `json:"setupVersion"`
	Accounts          map[string]windowsSandboxAccount `json:"accounts"`
	ReadCapabilitySID string                           `json:"readCapabilitySid"`
	Rules             []windowsFirewallRuleSpec        `json:"rules"`
	CreatedAt         string                           `json:"createdAt"`
	UpdatedAt         string                           `json:"updatedAt"`
}

type windowsSandboxCredential struct {
	Username string `json:"username"`
	Password string `json:"password"` // DPAPI protected, base64 standard
}

type windowsSandboxCredentials struct {
	Version  int                                 `json:"version"`
	Accounts map[string]windowsSandboxCredential `json:"accounts"`
}

func windowsSandboxStateDir() string {
	if v := strings.TrimSpace(os.Getenv("SANDBOX_STATE_DIR")); v != "" {
		if abs, err := filepath.Abs(v); err == nil {
			return filepath.Clean(abs)
		}
		return filepath.Clean(v)
	}
	return filepath.Clean(config.ResolveXDGPaths().SandboxStateDir)
}

func windowsSandboxRoot() string {
	return filepath.Join(windowsSandboxStateDir(), windowsSandboxDirName)
}

func windowsSandboxMarkerPath() string {
	return filepath.Join(windowsSandboxRoot(), "setup.json")
}

func windowsSandboxCredentialsPath() string {
	return filepath.Join(windowsSandboxRoot(), "credentials.json")
}

func windowsSandboxSetupCommand() string { return "mawam sandbox-setup" }

func windowsSandboxNetworkPolicyRules(accounts map[string]windowsSandboxAccount) []windowsFirewallRuleSpec {
	nonLoopback := nonLoopbackRemoteAddresses()
	loopback := loopbackRemoteAddresses()
	var rules []windowsFirewallRuleSpec
	add := func(id, name, direction string, remotes []string, sid string) {
		rules = append(rules, windowsFirewallRuleSpec{
			ID: id, Name: name, Direction: direction, Action: "Block",
			RemoteAddresses: append([]string(nil), remotes...), LocalUserSID: sid, Protocol: "Any",
		})
	}
	if a, ok := accounts[roleOffline]; ok {
		add("offline_out_nonloopback", "MawamSandboxOffline-BlockOutboundNonLoopback", "Outbound", nonLoopback, a.SID)
		add("offline_in_nonloopback", "MawamSandboxOffline-BlockInboundNonLoopback", "Inbound", nonLoopback, a.SID)
		add("offline_out_loopback", "MawamSandboxOffline-BlockLoopbackOutbound", "Outbound", loopback, a.SID)
	}
	if a, ok := accounts[roleLocal]; ok {
		add("local_out_nonloopback", "MawamSandboxLocal-BlockOutboundNonLoopback", "Outbound", nonLoopback, a.SID)
		add("local_in_nonloopback", "MawamSandboxLocal-BlockInboundNonLoopback", "Inbound", nonLoopback, a.SID)
		add("local_out_loopback", "MawamSandboxLocal-BlockLoopbackOutbound", "Outbound", loopback, a.SID)
	}
	return rules
}

func nonLoopbackRemoteAddresses() []string {
	return []string{
		"0.0.0.0-126.255.255.255",
		"128.0.0.0-255.255.255.255",
		"::",
		"::2-ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff",
	}
}

func loopbackRemoteAddresses() []string {
	return []string{"127.0.0.0/255.0.0.0", "::/127"}
}

func readWindowsSandboxMarker() (windowsSandboxMarker, error) {
	var m windowsSandboxMarker
	raw, err := os.ReadFile(windowsSandboxMarkerPath())
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return m, fmt.Errorf("damaged Windows sandbox marker: %w", err)
	}
	return m, nil
}

func readWindowsSandboxCredentials() (windowsSandboxCredentials, error) {
	var c windowsSandboxCredentials
	raw, err := os.ReadFile(windowsSandboxCredentialsPath())
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		return c, fmt.Errorf("damaged Windows sandbox credentials: %w", err)
	}
	return c, nil
}

func dpapiProtect(plain []byte) ([]byte, error) {
	in := windows.DataBlob{Size: uint32(len(plain)), Data: &plain[0]}
	entropy := []byte("MasihAwam.Workspace.WindowsSandbox.v1")
	ent := windows.DataBlob{Size: uint32(len(entropy)), Data: &entropy[0]}
	var out windows.DataBlob
	if err := windows.CryptProtectData(&in, nil, &ent, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte(nil), unsafe.Slice(out.Data, out.Size)...), nil
}

func dpapiUnprotect(blob []byte) ([]byte, error) {
	if len(blob) == 0 {
		return nil, errors.New("empty DPAPI blob")
	}
	in := windows.DataBlob{Size: uint32(len(blob)), Data: &blob[0]}
	entropy := []byte("MasihAwam.Workspace.WindowsSandbox.v1")
	ent := windows.DataBlob{Size: uint32(len(entropy)), Data: &entropy[0]}
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(&in, nil, &ent, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte(nil), unsafe.Slice(out.Data, out.Size)...), nil
}

func decodeWindowsPassword(encoded string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	plain, err := dpapiUnprotect(raw)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func randomWindowsSandboxPassword() (string, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	// Guarantee mixed classes for local password policy compatibility.
	return "Ma1!" + base64.RawURLEncoding.EncodeToString(buf), nil
}

func createOrRefreshWindowsSandboxUser(name, password string) error {
	const (
		userPrivUser         = 1
		ufScript             = 0x0001
		ufDontExpirePasswd   = 0x10000
		ufPasswdCantChange   = 0x0040
		usersGroupSID        = "S-1-5-32-545"
		errorUserExists      = 2224 // NERR_UserExists
		errorGroupExists     = 2223 // NERR_GroupExists
		errorAliasExists     = 1379 // ERROR_ALIAS_EXISTS returned by NetLocalGroupAdd
		errorMemberExists    = 1378 // ERROR_MEMBER_IN_ALIAS / NERR_MemberExists
		statusSuccess        = 0
		netapi               = "netapi32.dll"
		userInfoLevel1       = 1
		userInfoSetPassword  = 1003
		localGroupInfoLevel1 = 1
		localGroupAddMembers = 3
	)
	netapiDLL := windows.NewLazySystemDLL(netapi)
	procNetUserAdd := netapiDLL.NewProc("NetUserAdd")
	procNetUserSetInfo := netapiDLL.NewProc("NetUserSetInfo")
	procNetLocalGroupAdd := netapiDLL.NewProc("NetLocalGroupAdd")
	procNetLocalGroupAddMembers := netapiDLL.NewProc("NetLocalGroupAddMembers")
	procNetLocalGroupGetMembers := netapiDLL.NewProc("NetLocalGroupGetMembers")
	procNetApiBufferFree := netapiDLL.NewProc("NetApiBufferFree")
	_ = procNetLocalGroupGetMembers
	_ = procNetApiBufferFree

	name16, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	pass16, err := windows.UTF16PtrFromString(password)
	if err != nil {
		return err
	}
	type userInfo1 struct {
		Name        *uint16
		Password    *uint16
		PasswordAge uint32
		Priv        uint32
		HomeDir     *uint16
		Comment     *uint16
		Flags       uint32
		ScriptPath  *uint16
	}
	info := userInfo1{
		Name: name16, Password: pass16, Priv: userPrivUser,
		Flags: ufScript | ufDontExpirePasswd | ufPasswdCantChange,
	}
	var parmErr uint32
	r1, _, _ := procNetUserAdd.Call(0, userInfoLevel1, uintptr(unsafe.Pointer(&info)), uintptr(unsafe.Pointer(&parmErr)))
	runtime.KeepAlive(info)
	runtime.KeepAlive(name16)
	runtime.KeepAlive(pass16)
	if r1 != statusSuccess {
		// Existing account (or policy-owned flags): reset only the password, preserving account flags.
		type userInfo1003 struct{ Password *uint16 }
		updInfo := userInfo1003{Password: pass16}
		r2, _, _ := procNetUserSetInfo.Call(0, uintptr(unsafe.Pointer(name16)), userInfoSetPassword, uintptr(unsafe.Pointer(&updInfo)), 0)
		runtime.KeepAlive(updInfo)
		runtime.KeepAlive(name16)
		runtime.KeepAlive(pass16)
		if r2 != statusSuccess {
			return fmt.Errorf("create or update local sandbox user %s failed (add=%d set=%d)", name, r1, r2)
		}
	}
	// Ensure the dedicated sandbox group exists.
	group16, err := windows.UTF16PtrFromString(windowsSandboxGroup)
	if err != nil {
		return err
	}
	comment16, _ := windows.UTF16PtrFromString("Masih Awam Workspace sandbox accounts (managed)")
	type localGroupInfo1 struct {
		Name    *uint16
		Comment *uint16
	}
	gi := localGroupInfo1{Name: group16, Comment: comment16}
	rg, _, _ := procNetLocalGroupAdd.Call(0, localGroupInfoLevel1, uintptr(unsafe.Pointer(&gi)), 0)
	runtime.KeepAlive(gi)
	runtime.KeepAlive(group16)
	runtime.KeepAlive(comment16)
	if rg != statusSuccess && rg != errorGroupExists && rg != errorAliasExists {
		return fmt.Errorf("create local group %s failed (%d)", windowsSandboxGroup, rg)
	}
	// Ensure membership in Users and the sandbox group.
	addToGroup := func(group string) {
		g16, _ := windows.UTF16PtrFromString(group)
		type membersInfo3 struct{ DomainAndName *uint16 }
		member := membersInfo3{DomainAndName: name16}
		status, _, _ := procNetLocalGroupAddMembers.Call(0, uintptr(unsafe.Pointer(g16)), localGroupAddMembers, uintptr(unsafe.Pointer(&member)), 1)
		_ = status // already-member returns a non-zero status and is not an error here
		runtime.KeepAlive(g16)
		runtime.KeepAlive(member)
		runtime.KeepAlive(name16)
	}
	addToGroup("Users")
	addToGroup(windowsSandboxGroup)
	// Verify the account SID resolves and the account is enabled.
	sid, _, _, err := windows.LookupSID("", name)
	if err != nil {
		return fmt.Errorf("resolve sandbox user %s: %w", name, err)
	}
	if sid.String() == "" {
		return fmt.Errorf("resolve sandbox user %s produced empty SID", name)
	}
	if enabled, err := windowsLocalUserEnabled(name); err != nil {
		return err
	} else if !enabled {
		return fmt.Errorf("sandbox user %s is disabled", name)
	}
	// Hide the sandbox accounts from the Windows sign-in screen (best-effort).
	hideWindowsSandboxUserFromSignIn(name)
	_ = usersGroupSID
	_ = errorUserExists
	_ = errorMemberExists
	return nil
}

func windowsLocalUserEnabled(name string) (bool, error) {
	netapi := windows.NewLazySystemDLL("netapi32.dll")
	procNetUserGetInfo := netapi.NewProc("NetUserGetInfo")
	procNetApiBufferFree := netapi.NewProc("NetApiBufferFree")
	name16, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return false, err
	}
	var buf unsafe.Pointer
	r1, _, _ := procNetUserGetInfo.Call(0, uintptr(unsafe.Pointer(name16)), 1, uintptr(unsafe.Pointer(&buf)))
	runtime.KeepAlive(name16)
	if r1 != 0 || buf == nil {
		return false, fmt.Errorf("read local user %s failed (%d)", name, r1)
	}
	defer procNetApiBufferFree.Call(uintptr(buf))
	type userInfo1 struct {
		Name        *uint16
		Password    *uint16
		PasswordAge uint32
		Priv        uint32
		HomeDir     *uint16
		Comment     *uint16
		Flags       uint32
		ScriptPath  *uint16
	}
	info := (*userInfo1)(buf)
	const ufAccountDisable = 0x0002
	return info.Flags&ufAccountDisable == 0, nil
}

func hideWindowsSandboxUserFromSignIn(name string) {
	advapi := windows.NewLazySystemDLL("advapi32.dll")
	procRegCreateKeyEx := advapi.NewProc("RegCreateKeyExW")
	procRegSetValueEx := advapi.NewProc("RegSetValueExW")
	procRegCloseKey := advapi.NewProc("RegCloseKey")
	const (
		hkeyLocalMachine = 0x80000002
		keyWrite         = 0x00020006
		regDword         = 4
		regOptionNonVol  = 0
	)
	path16, _ := windows.UTF16PtrFromString(`SOFTWARE\Microsoft\Windows NT\CurrentVersion\Winlogon\SpecialAccounts\UserList`)
	var key windows.Handle
	var disp uint32
	r1, _, _ := procRegCreateKeyEx.Call(hkeyLocalMachine, uintptr(unsafe.Pointer(path16)), 0, 0, regOptionNonVol, keyWrite, 0, uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&disp)))
	runtime.KeepAlive(path16)
	if r1 != 0 || key == 0 {
		return
	}
	defer procRegCloseKey.Call(uintptr(key))
	name16, _ := windows.UTF16PtrFromString(name)
	zero := uint32(0)
	_, _, _ = procRegSetValueEx.Call(uintptr(key), uintptr(unsafe.Pointer(name16)), 0, regDword, uintptr(unsafe.Pointer(&zero)), 4)
	runtime.KeepAlive(name16)
	runtime.KeepAlive(zero)
}

var safeWindowsRuleName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._-]{0,127}$`)

func runPowerShellScript(ctx context.Context, script string) (string, error) {
	encoded := encodeUTF16LEBase64(script)
	sysRoot := strings.TrimSpace(os.Getenv("SystemRoot"))
	if sysRoot == "" {
		sysRoot = `C:\Windows`
	}
	psExe := filepath.Join(sysRoot, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	cmd := exec.CommandContext(ctx, psExe, "-NoLogo", "-NoProfile", "-NonInteractive", "-EncodedCommand", encoded)
	cmd.Env = windowsSystemEnv(os.Environ())
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: uint32(0x08000000)}
	var out limitedBuffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		return strings.TrimSpace(out.String()), fmt.Errorf("powershell failed: %w (%s)", err, boundOutput(out.String()))
	}
	return strings.TrimSpace(out.String()), nil
}

func encodeUTF16LEBase64(s string) string {
	u := windows.StringToUTF16(s)
	for len(u) > 0 && u[len(u)-1] == 0 {
		u = u[:len(u)-1]
	}
	raw := make([]byte, 0, len(u)*2)
	for _, v := range u {
		raw = append(raw, byte(v), byte(v>>8))
	}
	return base64.StdEncoding.EncodeToString(raw)
}

func verifyWindowsFirewallPolicy(ctx context.Context, m windowsSandboxMarker) error {
	expected := windowsSandboxNetworkPolicyRules(m.Accounts)
	if len(expected) == 0 {
		return errors.New("Windows sandbox marker has no network policy rules")
	}
	byID := map[string]windowsFirewallRuleSpec{}
	for _, r := range m.Rules {
		byID[r.ID] = r
	}
	var sb strings.Builder
	sb.WriteString("$ProgressPreference = 'SilentlyContinue'\n")
	sb.WriteString("$ErrorActionPreference = 'Stop'\n")
	sb.WriteString("try {\n")
	sb.WriteString("$profiles = Get-NetFirewallProfile -PolicyStore ActiveStore\n")
	sb.WriteString("foreach ($p in $profiles) { if (-not [bool]$p.Enabled) { throw ('disabled firewall profile: ' + $p.Name) } }\n")
	for _, want := range expected {
		actualSpec, ok := byID[want.ID]
		if !ok {
			return fmt.Errorf("Windows sandbox marker is missing firewall policy rule %q", want.ID)
		}
		if !safeWindowsRuleName.MatchString(actualSpec.Name) {
			return fmt.Errorf("unsafe firewall rule name %q", actualSpec.Name)
		}
		if actualSpec.Direction != want.Direction || actualSpec.Action != want.Action || actualSpec.LocalUserSID != want.LocalUserSID || actualSpec.Protocol != want.Protocol {
			return fmt.Errorf("firewall rule policy mismatch for %q", want.ID)
		}
		if strings.Join(actualSpec.RemoteAddresses, ",") != strings.Join(want.RemoteAddresses, ",") {
			return fmt.Errorf("firewall rule remote address mismatch for %q", want.ID)
		}
		// Validate the system rule exists and matches the marker exactly.
		nameEsc := strings.ReplaceAll(actualSpec.Name, "'", "''")
		sb.WriteString("$r = Get-NetFirewallRule -DisplayName '" + nameEsc + "' -ErrorAction Stop\n")
		sb.WriteString("if (-not [bool]$r.Enabled) { throw 'rule disabled: " + nameEsc + "' }\n")
		sb.WriteString("if ([string]$r.Direction -ne '" + want.Direction + "') { throw 'rule direction mismatch: " + nameEsc + "' }\n")
		sb.WriteString("if ([string]$r.Action -ne '" + want.Action + "') { throw 'rule action mismatch: " + nameEsc + "' }\n")
		sb.WriteString("$af = $r | Get-NetFirewallAddressFilter\n")
		sb.WriteString("$sf = $r | Get-NetFirewallSecurityFilter\n")
		sidEsc := strings.ReplaceAll(actualSpec.LocalUserSID, "'", "''")
		sb.WriteString("if ([string]$sf.LocalUser -notmatch [regex]::Escape('" + sidEsc + "')) { throw 'rule local user mismatch: " + nameEsc + "' }\n")
		// Align address list shape regardless of how PowerShell splits CIDR/range strings.
		sb.WriteString("$gotAddr = (@($af.RemoteAddress) | ForEach-Object { ([string]$_).Replace(' ', '') }) -join ','\n")
		addrList := make([]string, len(want.RemoteAddresses))
		for i, a := range want.RemoteAddresses {
			addrList[i] = strings.ReplaceAll(strings.ReplaceAll(a, " ", ""), "'", "''")
		}
		sb.WriteString("$wantAddr = '" + strings.Join(addrList, ",") + "'\n")
		sb.WriteString("if ($gotAddr -ne $wantAddr) { throw ('rule addresses mismatch: " + nameEsc + " got=' + $gotAddr) }\n")
	}
	sb.WriteString("Write-Output 'OK'\n")
	sb.WriteString("} catch { Write-Output ('ERROR: ' + $_.Exception.Message); exit 2 }\n")
	out, err := runPowerShellScript(ctx, sb.String())
	if err != nil {
		return fmt.Errorf("Windows firewall policy verification failed: %w", err)
	}
	if !strings.Contains(out, "OK") {
		return fmt.Errorf("Windows firewall policy verification did not confirm OK: %s", out)
	}
	return nil
}

func verifyWindowsSandboxAccount(name, expectedSID string) error {
	sid, _, accType, err := windows.LookupSID("", name)
	if err != nil {
		return fmt.Errorf("sandbox account %s is missing: %w", name, err)
	}
	const sidTypeUser = 1
	if accType != sidTypeUser {
		return fmt.Errorf("sandbox principal %s is not a local user account", name)
	}
	if expectedSID != "" && !strings.EqualFold(sid.String(), expectedSID) {
		return fmt.Errorf("sandbox account %s SID changed", name)
	}
	enabled, err := windowsLocalUserEnabled(name)
	if err != nil {
		return err
	}
	if !enabled {
		return fmt.Errorf("sandbox account %s is disabled", name)
	}
	if sid.String() == windowsCurrentUserSID() {
		return fmt.Errorf("sandbox account %s must not be the interactive user", name)
	}
	// Reject privileged accounts: a sandbox principal must not be a member of Administrators.
	admins, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		return err
	}
	if inGroup, err := windowsAccountInGroup(name, admins); err == nil && inGroup {
		return fmt.Errorf("sandbox account %s must not be a member of Administrators", name)
	}
	return nil
}

func windowsCurrentUserSID() string {
	tok, err := windows.OpenCurrentProcessToken()
	if err != nil {
		return ""
	}
	defer tok.Close()
	u, err := tok.GetTokenUser()
	if err != nil {
		return ""
	}
	return u.User.Sid.String()
}

func windowsAccountInGroup(username string, groupSID *windows.SID) (bool, error) {
	// Enumerate local group members via netapi32 to avoid needing a token for the account.
	netapi := windows.NewLazySystemDLL("netapi32.dll")
	procNetLocalGroupGetMembers := netapi.NewProc("NetLocalGroupGetMembers")
	procNetApiBufferFree := netapi.NewProc("NetApiBufferFree")
	groupName := ""
	if groupSID != nil {
		if n, err := windowsLookupAccountSIDName(groupSID); err == nil {
			groupName = n
		}
	}
	if groupName == "" {
		return false, errors.New("cannot resolve group name")
	}
	g16, err := windows.UTF16PtrFromString(groupName)
	if err != nil {
		return false, err
	}
	u16, err := windows.UTF16PtrFromString(username)
	if err != nil {
		return false, err
	}
	const localGroupInfoLevel3 = 3
	type membersInfo3 struct{ DomainAndName *uint16 }
	var buf unsafe.Pointer
	var entriesRead, totalEntries uint32
	var resume uintptr
	for {
		r1, _, _ := procNetLocalGroupGetMembers.Call(0, uintptr(unsafe.Pointer(g16)), localGroupInfoLevel3, uintptr(unsafe.Pointer(&buf)), 0xffffffff, uintptr(unsafe.Pointer(&entriesRead)), uintptr(unsafe.Pointer(&totalEntries)), uintptr(unsafe.Pointer(&resume)))
		if r1 != 0 && r1 != 234 { // ERROR_MORE_DATA = 234
			if buf != nil {
				procNetApiBufferFree.Call(uintptr(buf))
			}
			return false, fmt.Errorf("enumerate group %s failed (%d)", groupName, r1)
		}
		if buf != nil && entriesRead > 0 {
			arr := unsafe.Slice((*membersInfo3)(buf), entriesRead)
			for i := range arr {
				memberName := windows.UTF16PtrToString(arr[i].DomainAndName)
				if strings.EqualFold(memberName, username) || strings.HasSuffix(strings.ToLower(memberName), `\`+strings.ToLower(username)) {
					procNetApiBufferFree.Call(uintptr(buf))
					runtime.KeepAlive(g16)
					runtime.KeepAlive(u16)
					return true, nil
				}
			}
		}
		if buf != nil {
			procNetApiBufferFree.Call(uintptr(buf))
		}
		buf = nil
		if r1 == 0 {
			break
		}
	}
	runtime.KeepAlive(g16)
	runtime.KeepAlive(u16)
	return false, nil
}

func windowsLookupAccountSIDName(sid *windows.SID) (string, error) {
	name := make([]uint16, 256)
	domain := make([]uint16, 256)
	nameLen := uint32(len(name))
	domainLen := uint32(len(domain))
	var use uint32
	if err := windows.LookupAccountSid(nil, sid, &name[0], &nameLen, &domain[0], &domainLen, &use); err != nil {
		return "", err
	}
	return windows.UTF16ToString(name[:nameLen]), nil
}

func verifyWindowsSandboxState(ctx context.Context) (windowsSandboxMarker, error) {
	m, err := readWindowsSandboxMarker()
	if err != nil {
		return m, err
	}
	if m.Version != 1 || m.SetupVersion != windowsSandboxSetupVersion {
		return m, fmt.Errorf("Windows sandbox setup marker version %d/%d is incompatible", m.Version, m.SetupVersion)
	}
	for _, role := range []string{roleOffline, roleLocal, roleOnline} {
		acct, ok := m.Accounts[role]
		if !ok || strings.TrimSpace(acct.Username) == "" || strings.TrimSpace(acct.SID) == "" {
			return m, fmt.Errorf("Windows sandbox marker is missing the %s account", role)
		}
		if err := verifyWindowsSandboxAccount(acct.Username, acct.SID); err != nil {
			return m, err
		}
	}
	if m.ReadCapabilitySID == "" {
		return m, errors.New("Windows sandbox marker is missing the read capability SID")
	}
	if _, err := windows.StringToSid(m.ReadCapabilitySID); err != nil {
		return m, fmt.Errorf("invalid read capability SID: %w", err)
	}
	creds, err := readWindowsSandboxCredentials()
	if err != nil {
		return m, fmt.Errorf("Windows sandbox credentials are missing or unreadable: %w", err)
	}
	if creds.Version != 1 {
		return m, errors.New("Windows sandbox credentials version mismatch")
	}
	for _, role := range []string{roleOffline, roleLocal, roleOnline} {
		c, ok := creds.Accounts[role]
		if !ok || !strings.EqualFold(c.Username, m.Accounts[role].Username) {
			return m, fmt.Errorf("Windows sandbox credentials do not match the %s account", role)
		}
		pw, err := decodeWindowsPassword(c.Password)
		if err != nil || pw == "" {
			return m, fmt.Errorf("Windows sandbox credentials for %s cannot be decrypted", role)
		}
		if err := verifyWindowsAccountLogon(c.Username, pw); err != nil {
			return m, fmt.Errorf("Windows sandbox account %s logon failed: %w", c.Username, err)
		}
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if windowsSandboxTestAllowMarkerRuleOverride != nil {
		if err := windowsSandboxTestAllowMarkerRuleOverride(&m); err != nil {
			return m, err
		}
	} else {
		verifyCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
		if err := verifyWindowsFirewallPolicy(verifyCtx, m); err != nil {
			return m, err
		}
	}
	if err := verifyWindowsSandboxWFP(m); err != nil {
		return m, err
	}
	return m, nil
}

func verifyWindowsAccountLogon(username, password string) error {
	advapi := windows.NewLazySystemDLL("advapi32.dll")
	procLogonUser := advapi.NewProc("LogonUserW")
	user16, _ := windows.UTF16PtrFromString(username)
	domain16, _ := windows.UTF16PtrFromString(".")
	pass16, _ := windows.UTF16PtrFromString(password)
	var token windows.Handle
	const logon32LogonInteractive = 2
	const logon32ProviderDefault = 0
	r1, _, e1 := procLogonUser.Call(
		uintptr(unsafe.Pointer(user16)), uintptr(unsafe.Pointer(domain16)), uintptr(unsafe.Pointer(pass16)),
		logon32LogonInteractive, logon32ProviderDefault, uintptr(unsafe.Pointer(&token)))
	runtime.KeepAlive(user16)
	runtime.KeepAlive(domain16)
	runtime.KeepAlive(pass16)
	if r1 == 0 {
		return fmt.Errorf("LogonUserW: %w", e1)
	}
	_ = windows.CloseHandle(token)
	return nil
}
