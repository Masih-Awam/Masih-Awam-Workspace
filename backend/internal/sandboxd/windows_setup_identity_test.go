package sandboxd

import (
	"strings"
	"testing"
)

func TestValidateWindowsSandboxSetupOwnerIdentity(t *testing.T) {
	const sid = "S-1-5-21-111-222-333-1001"
	if err := validateWindowsSandboxSetupOwnerIdentity(sid, sid); err != nil {
		t.Fatalf("same SID should be accepted: %v", err)
	}
	if err := validateWindowsSandboxSetupOwnerIdentity(strings.ToLower(sid), sid); err != nil {
		t.Fatalf("case-insensitive same SID should be accepted: %v", err)
	}
	for _, tc := range []struct {
		name  string
		owner string
		elev  string
	}{
		{"different account", sid, "S-1-5-21-111-222-333-1002"},
		{"empty owner", "", sid},
		{"empty elevated", sid, " "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := validateWindowsSandboxSetupOwnerIdentity(tc.owner, tc.elev)
			if err == nil {
				t.Fatal("expected identity mismatch to fail closed")
			}
			if tc.name == "different account" && !strings.Contains(err.Error(), "cross-account UAC elevation is not supported") {
				t.Fatalf("expected cross-account guidance, got %v", err)
			}
		})
	}
}

func TestParseWindowsSandboxSetupCLIArgs(t *testing.T) {
	parsed, err := parseWindowsSandboxSetupCLIArgs([]string{"--elevated", "--state-dir", `C:\state dir`, "--owner-sid", "S-1-5-21-1"})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if !parsed.Elevated || parsed.StateDir != `C:\state dir` || parsed.OwnerSID != "S-1-5-21-1" {
		t.Fatalf("unexpected parsed args: %+v", parsed)
	}
	for _, args := range [][]string{
		{"--state-dir"},
		{"--state-dir", ""},
		{"--owner-sid"},
		{"--owner-sid", " "},
		{"--unknown"},
	} {
		if _, err := parseWindowsSandboxSetupCLIArgs(args); err == nil {
			t.Fatalf("expected args %v to be rejected", args)
		}
	}
}
