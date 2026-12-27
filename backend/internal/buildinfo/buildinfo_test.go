package buildinfo_test

import (
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/buildinfo"
)

func TestKnownReflectsInjectedRevision(t *testing.T) {
	prev := buildinfo.Revision
	t.Cleanup(func() { buildinfo.Revision = prev })

	buildinfo.Revision = buildinfo.Unknown
	if buildinfo.Known() {
		t.Fatal("an un-injected revision must not count as known")
	}
	buildinfo.Revision = ""
	if buildinfo.Known() {
		t.Fatal("an empty revision must not count as known")
	}
	buildinfo.Revision = "c3424ad22c07c4be76284cfedc29015b65c4e5cc"
	if !buildinfo.Known() {
		t.Fatal("an injected revision must count as known")
	}
}

func TestVersionIdentityReflectsInjectedValues(t *testing.T) {
	prevVersion, prevRevision := buildinfo.Version, buildinfo.Revision
	t.Cleanup(func() { buildinfo.Version, buildinfo.Revision = prevVersion, prevRevision })

	buildinfo.Version = buildinfo.Unknown
	buildinfo.Revision = buildinfo.Unknown
	if buildinfo.VersionKnown() {
		t.Fatal("an un-injected version must not count as known")
	}
	if got := buildinfo.DisplayVersion(); got != "dev" {
		t.Fatalf("DisplayVersion without version = %q, want dev", got)
	}
	if got := buildinfo.Identity(); got != "dev (commit unknown)" {
		t.Fatalf("Identity without injected values = %q", got)
	}

	buildinfo.Version = "0.1.1"
	buildinfo.Revision = "c3424ad22c07c4be76284cfedc29015b65c4e5cc"
	if !buildinfo.VersionKnown() {
		t.Fatal("an injected version must count as known")
	}
	if got := buildinfo.Identity(); got != "0.1.1 (commit c3424ad22c07c4be76284cfedc29015b65c4e5cc)" {
		t.Fatalf("Identity = %q", got)
	}
}
