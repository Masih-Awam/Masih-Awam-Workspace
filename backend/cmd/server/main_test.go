package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func serveOn(t *testing.T, status int) string {
	t.Helper()
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(status)
	}))
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv.Listener = ln
	srv.Start()
	t.Cleanup(srv.Close)
	return ln.Addr().String()[strings.LastIndex(ln.Addr().String(), ":")+1:]
}

func TestHealthcheckExitCodes(t *testing.T) {
	t.Setenv("PORT", serveOn(t, http.StatusOK))
	if code := healthcheck(); code != 0 {
		t.Fatalf("healthy server: exit %d, want 0", code)
	}
	t.Setenv("PORT", serveOn(t, http.StatusServiceUnavailable))
	if code := healthcheck(); code != 1 {
		t.Fatalf("unhealthy server: exit %d, want 1", code)
	}
	t.Setenv("PORT", "1")
	if code := healthcheck(); code != 1 {
		t.Fatalf("nothing listening: exit %d, want 1", code)
	}
}
