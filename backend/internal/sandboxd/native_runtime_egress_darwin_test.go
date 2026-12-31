//go:build darwin && amd64

package sandboxd

import (
	"os"
	"testing"
)

// TestNativeDarwinRuntimeEgressGate is the macOS AMD64 native runtime gate. It
// exercises actual Seatbelt policy enforcement through the public workload
// admission path; it must run on a native macOS host or owner-authorized macOS
// CI runner (Linux hosts cannot execute it).
func TestNativeDarwinRuntimeEgressGate(t *testing.T) {
	if _, err := os.Stat(seatbeltBin); err != nil {
		t.Skipf("macOS sandbox-exec unavailable at %s: %v", seatbeltBin, err)
	}
	caps := DetectCapabilities()
	if !caps.Seatbelt || !caps.RuntimeEgressIsolation {
		t.Fatalf("macOS native capability detection did not verify Seatbelt runtime egress policy: %+v", caps)
	}
	runNativeRuntimeEgressGate(t, true)
}
