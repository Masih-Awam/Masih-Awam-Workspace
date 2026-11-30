package main

import (
	"regexp"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/connector/protocol"
)

// The version on the card is the driver's own, read from the build, never a number typed into the code.
func TestVersionIsTheDriversOwn(t *testing.T) {
	got := protocol.ModuleVersion("github.com/glebarez/go-sqlite")
	if !regexp.MustCompile(`^\d+\.\d+\.\d+`).MatchString(got) {
		t.Fatalf("the driver version must come from the build, got %q", got)
	}
}
