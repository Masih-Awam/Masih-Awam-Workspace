//go:build windows

package sandboxd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows"
)

func windowsSandboxUsernameForRole(role string) string {
	switch role {
	case roleOffline:
		return "MawamSandboxOffline"
	case roleLocal:
		return "MawamSandboxLocal"
	case roleOnline:
		return "MawamSandboxOnline"
	}
	return ""
}

var (
	windowsCapabilityMu       sync.Mutex
	windowsCapabilityCached   SandboxCapabilities
	windowsCapabilityCacheKey string
	windowsCapabilityCachedAt time.Time
	windowsCapabilityTTL      = 2 * time.Second
)

func windowsSandboxMarkerSignature() string {
	root := windowsSandboxRoot()
	var b strings.Builder
	for _, name := range []string{"setup.json", "credentials.json"} {
		p := filepath.Join(root, name)
		if st, err := os.Stat(p); err == nil {
			fmt.Fprintf(&b, "%s:%d:%d;", name, st.ModTime().UnixNano(), st.Size())
		} else {
			fmt.Fprintf(&b, "%s:missing;", name)
		}
	}
	return b.String()
}

func invalidateWindowsSandboxCapabilityCache() {
	windowsCapabilityMu.Lock()
	windowsCapabilityCacheKey = ""
	windowsCapabilityCachedAt = time.Time{}
	windowsCapabilityMu.Unlock()
}

// detectWindowsCapabilities probes the native Windows sandbox driver truthfully.
func detectWindowsCapabilities(requested SandboxDriver) SandboxCapabilities {
	key := windowsSandboxMarkerSignature() + "|" + string(requested)
	windowsCapabilityMu.Lock()
	if key == windowsCapabilityCacheKey && time.Since(windowsCapabilityCachedAt) < windowsCapabilityTTL {
		caps := windowsCapabilityCached
		windowsCapabilityMu.Unlock()
		return caps
	}
	windowsCapabilityMu.Unlock()

	caps := SandboxCapabilities{ActiveDriver: DriverWindows, Resources: ResourceCapabilities{}}
	blocked := func(reason string, setupRequired bool) SandboxCapabilities {
		caps.ActiveDriver = DriverWindows
		caps.DegradedMode = true
		caps.SetupRequired = setupRequired
		if setupRequired {
			caps.SetupCommand = windowsSandboxSetupCommand()
		}
		caps.BlockedReason = reason
		return caps
	}
	if runtime.GOARCH != "amd64" {
		caps.ActiveDriver = DriverBasic
		caps.DegradedMode = true
		caps.BlockedReason = "native Windows sandbox requires Windows AMD64 (got " + runtime.GOARCH + ")"
		caps.SetupRequired = false
		return caps
	}
	ver := windows.RtlGetVersion()
	if ver.MajorVersion < 10 || (ver.MajorVersion == 10 && ver.BuildNumber < minWindowsBuild) {
		caps.ActiveDriver = DriverBasic
		caps.DegradedMode = true
		caps.BlockedReason = fmt.Sprintf("native Windows sandbox requires Windows 10 build %d or later (found %d.%d build %d)", minWindowsBuild, ver.MajorVersion, ver.MinorVersion, ver.BuildNumber)
		return caps
	}
	if requested == DriverBasic {
		caps.ActiveDriver = DriverBasic
		caps.DegradedMode = true
		caps.BlockedReason = "basic driver forced via SANDBOX_DRIVER=basic; native Windows sandbox is disabled"
		return caps
	}
	if requested != DriverAuto && requested != DriverWindows {
		caps.ActiveDriver = DriverBasic
		caps.DegradedMode = true
		caps.BlockedReason = fmt.Sprintf("driver %q is not available on Windows; use SANDBOX_DRIVER=windows-restricted or auto", requested)
		return caps
	}
	if _, statErr := os.Stat(windowsSandboxMarkerPath()); statErr != nil {
		caps = blocked("Native Windows sandbox setup is not provisioned. Run `mawam sandbox-setup` from an elevated prompt (or approve the UAC prompt) to create restricted sandbox accounts and firewall rules.", true)
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
		_, err := verifyWindowsSandboxState(ctx)
		cancel()
		if err != nil {
			// Verification failures are repairable through the elevated setup command unless
			// the host itself is unsupported (checked above), so always surface remediation.
			caps = blocked("Native Windows sandbox verification failed: "+err.Error()+". Run `mawam sandbox-setup` to verify and repair the native Windows sandbox.", true)
		} else {
			caps.FilesystemIsolation = true
			caps.ProcessIsolation = true
			caps.NetworkIsolation = true
			// verifyWindowsSandboxState verified the native firewall rules and
			// persistent WFP filters for the runtime roleLocal account through OS
			// readback. roleLocal permits the host-reachable loopback listener and
			// blocks outbound TCP/UDP and non-loopback inbound/outbound traffic.
			caps.RuntimeEgressIsolation = true
			caps.ResourceLimits = true
			caps.StorageQuotaIsolation = true
			caps.Resources = ResourceCapabilities{
				CPUTime: true, Memory: true, MaxProcesses: true,
				StorageQuota: true, StorageQuotaEnforcement: "trusted-supervisor",
			}
		}
	}

	windowsCapabilityMu.Lock()
	windowsCapabilityCacheKey = key
	windowsCapabilityCached = caps
	windowsCapabilityCachedAt = time.Now()
	windowsCapabilityMu.Unlock()
	return caps
}

func windowsSystemEnv(env []string) []string {
	// Ensure PowerShell and other trusted helpers have a deterministic Windows environment.
	needed := map[string]string{
		"SystemRoot": os.Getenv("SystemRoot"), "WINDIR": os.Getenv("WINDIR"),
		"SystemDrive": os.Getenv("SystemDrive"), "COMSPEC": os.Getenv("COMSPEC"),
		"PATH": os.Getenv("PATH"), "PATHEXT": os.Getenv("PATHEXT"),
	}
	if needed["SystemRoot"] == "" {
		needed["SystemRoot"] = `C:\Windows`
	}
	if needed["WINDIR"] == "" {
		needed["WINDIR"] = needed["SystemRoot"]
	}
	if needed["SystemDrive"] == "" {
		needed["SystemDrive"] = `C:`
	}
	if needed["COMSPEC"] == "" {
		needed["COMSPEC"] = filepath.Join(needed["SystemRoot"], "System32", "cmd.exe")
	}
	if needed["PATH"] == "" {
		needed["PATH"] = filepath.Join(needed["SystemRoot"], "System32") + `;` + needed["SystemRoot"]
	}
	if needed["PATHEXT"] == "" {
		needed["PATHEXT"] = `.COM;.EXE;.BAT;.CMD;.VBS;.VBE;.JS;.JSE;.WSF;.WSH;.MSC`
	}
	out := append([]string(nil), env...)
	has := map[string]bool{}
	for _, kv := range out {
		if i := strings.IndexByte(kv, '='); i > 0 {
			has[strings.ToLower(kv[:i])] = true
		}
	}
	for k, v := range needed {
		if v != "" && !has[strings.ToLower(k)] {
			out = append(out, k+"="+v)
		}
	}
	return out
}

func platformToolchainSandboxGate() (bool, string) {
	caps := detectWindowsCapabilities(DriverWindows)
	if caps.StrictReady() {
		return true, ""
	}
	reason := caps.BlockedReason
	if reason == "" {
		reason = "native Windows sandbox is not ready"
	}
	return false, "BLOCKED: " + reason + " Run `" + windowsSandboxSetupCommand() + "` to provision or repair the native Windows sandbox."
}
