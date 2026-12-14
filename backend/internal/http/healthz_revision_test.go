package httpapi_test

import (
	"net/http"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/buildinfo"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
)

func TestHealthzReportsSourceRevision(t *testing.T) {
	prev := buildinfo.Revision
	t.Cleanup(func() { buildinfo.Revision = prev })
	buildinfo.Revision = "c3424ad22c07c4be76284cfedc29015b65c4e5cc"

	e := newEnv(t, httpapi.Options{})
	r := e.apiCall("GET", "/healthz", "", nil)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("healthz = %d", r.StatusCode)
	}
	if got := r.Header.Get("X-Source-Revision"); got != buildinfo.Revision {
		t.Fatalf("X-Source-Revision = %q, want %q", got, buildinfo.Revision)
	}
}
