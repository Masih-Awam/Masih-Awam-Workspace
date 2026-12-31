package sandboxd

import (
	"os"
	"strings"
	"testing"
)

func TestSeatbeltRuntimeEgressProfileMatchesPortScopedPolicy(t *testing.T) {
	dir := t.TempDir()
	spec := shimSpec{
		WorkDir:        dir,
		TmpDir:         dir,
		RestrictEgress: true,
		BindPort:       41234,
	}
	profilePath, err := writeSeatbeltProfile(spec)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(profilePath)
	if err != nil {
		t.Fatal(err)
	}
	profile := string(raw)
	for _, want := range []string{
		"(deny default)",
		`(allow network-bind (local ip "localhost:41234"))`,
		`(allow network-inbound (local ip "localhost:41234"))`,
		"(deny network-outbound)",
	} {
		if !strings.Contains(profile, want) {
			t.Fatalf("runtime Seatbelt profile missing %q:\n%s", want, profile)
		}
	}
	for _, forbidden := range []string{
		`network-bind (local ip "localhost:*")`,
		`(allow network-outbound)`,
	} {
		if strings.Contains(profile, forbidden) {
			t.Fatalf("runtime Seatbelt profile contains over-broad rule %q:\n%s", forbidden, profile)
		}
	}
	// Without a valid BindPort, RestrictEgress must not grant any network bind/inbound rule.
	spec.BindPort = 0
	profilePath2, err := writeSeatbeltProfile(spec)
	if err != nil {
		t.Fatal(err)
	}
	raw2, _ := os.ReadFile(profilePath2)
	if strings.Contains(string(raw2), "network-bind") || strings.Contains(string(raw2), "network-inbound") || !strings.Contains(string(raw2), "(deny network-outbound)") {
		t.Fatalf("bindless runtime Seatbelt profile is not fail-closed:\n%s", raw2)
	}
}

func TestNativeDriversWithoutVerifiedRuntimeEgressAreDenied(t *testing.T) {
	for _, caps := range []SandboxCapabilities{
		{ActiveDriver: DriverSeatbelt, FilesystemIsolation: true, NetworkIsolation: true, RuntimeEgressIsolation: false},
		{ActiveDriver: DriverWindows, FilesystemIsolation: true, NetworkIsolation: true, RuntimeEgressIsolation: false},
		{ActiveDriver: DriverBasic, DegradedMode: true, RuntimeEgressIsolation: false},
	} {
		if err := validateWorkloadAdmission(caps, SandboxOptions{RestrictEgress: true, BindPort: 41234}); err == nil {
			t.Fatalf("driver %q advertised no verified runtime egress support but admission allowed RestrictEgress", caps.ActiveDriver)
		}
	}
}
