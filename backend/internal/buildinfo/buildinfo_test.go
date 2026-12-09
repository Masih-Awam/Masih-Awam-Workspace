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
