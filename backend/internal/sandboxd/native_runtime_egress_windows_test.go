//go:build windows && amd64

package sandboxd

import (
	"os"
	"testing"
)

// TestNativeWindowsRuntimeEgressGate is the Windows AMD64 native runtime gate.
// Provisioning requires the elevated `mawam sandbox-setup` step; a gate runner
// sets MAWAM_NATIVE_SANDBOX_REQUIRED=1 to fail rather than skip when the native
// sandbox is not provisioned.
func TestNativeWindowsRuntimeEgressGate(t *testing.T) {
	caps := DetectCapabilities()
	if !caps.StrictReady() || !caps.RuntimeEgressIsolation {
		if os.Getenv("MAWAM_NATIVE_SANDBOX_REQUIRED") == "1" {
			t.Fatalf("native Windows sandbox gate required but not ready: %+v", caps)
		}
		t.Skipf("native Windows sandbox is not provisioned/verified; run elevated `mawam sandbox-setup` then set MAWAM_NATIVE_SANDBOX_REQUIRED=1: %+v", caps)
	}
	runNativeRuntimeEgressGate(t, false)
}
