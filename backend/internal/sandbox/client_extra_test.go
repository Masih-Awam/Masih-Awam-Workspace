package sandbox_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandbox"
)

func TestToolchainRuntimeAndVideoMethods(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/toolchains":
			_, _ = w.Write([]byte(`[{"stack":"nodejs","name":"Node.js"}]`))
		case "/v1/readiness":
			_, _ = w.Write([]byte(`{"live":true,"ready":true}`))
		case "/v1/toolchains/nodejs/install":
			_, _ = w.Write([]byte(`{"stack":"nodejs","installed":"26.15.0"}`))
		case "/v1/toolchains/nodejs/verify":
			_, _ = w.Write([]byte(`{"ok":true}`))
		case "/v1/toolchains/nodejs/test":
			_, _ = w.Write([]byte(`{"ok":true,"total":2,"passed":2}`))
		case "/v1/runtime/p1/stop":
			_, _ = w.Write([]byte(`{"projectId":"p1","running":false}`))
		case "/v1/runtime/p1/status":
			_, _ = w.Write([]byte(`{"projectId":"p1","running":true}`))
		case "/v1/runtime/statuses":
			_, _ = w.Write([]byte(`[{"projectId":"p1","running":true}]`))
		case "/v1/video/render":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("mp4bytes"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := sandbox.New(srv.URL, "", token)
	ctx := context.Background()

	if items, err := c.ListToolchains(ctx); err != nil || len(items) != 1 || items[0].Stack != "nodejs" {
		t.Fatalf("ListToolchains: %+v %v", items, err)
	}
	if st, err := c.Readiness(ctx); err != nil || !st.Ready {
		t.Fatalf("Readiness: %+v %v", st, err)
	}
	if item, err := c.InstallToolchain(ctx, "nodejs"); err != nil || item.Installed != "26.15.0" {
		t.Fatalf("InstallToolchain: %+v %v", item, err)
	}
	if res, err := c.VerifyToolchain(ctx, "nodejs", nil, []string{"/"}); err != nil || !res.OK {
		t.Fatalf("VerifyToolchain: %+v %v", res, err)
	}
	if res, err := c.RunToolchainTests(ctx, "nodejs", nil, "all"); err != nil || !res.OK || res.Passed != 2 {
		t.Fatalf("RunToolchainTests: %+v %v", res, err)
	}
	if st, err := c.StopRuntime(ctx, "p1"); err != nil || st.Running {
		t.Fatalf("StopRuntime: %+v %v", st, err)
	}
	if st, err := c.RuntimeStatus(ctx, "p1"); err != nil || !st.Running {
		t.Fatalf("RuntimeStatus: %+v %v", st, err)
	}
	if sts, err := c.ListRuntimeStatuses(ctx); err != nil || len(sts) != 1 {
		t.Fatalf("ListRuntimeStatuses: %+v %v", sts, err)
	}
	resp, err := c.RenderVideo(ctx, sandbox.VideoRenderRequest{HTML: "<div></div>", Width: 100, Height: 100, FPS: 30, DurationS: 1})
	if err != nil {
		t.Fatalf("RenderVideo: %v", err)
	}
	b, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if string(b) != "mp4bytes" {
		t.Fatalf("RenderVideo body = %q", string(b))
	}
}

func TestAllErrorStatusMappingsAndProxyEdgeCases(t *testing.T) {
	cases := []struct {
		code int
		body string
		want error
	}{
		{http.StatusOK, `not-json`, sandbox.ErrFailed},
		{http.StatusNotFound, `{"error":"unknown_toolchain"}`, sandbox.ErrUnknownToolchain},
		{http.StatusNotFound, `{"error":"other"}`, sandbox.ErrUnknownEngine},
		{http.StatusConflict, `{"error":"nothing_to_skip"}`, sandbox.ErrNothingToSkip},
		{http.StatusConflict, `{"error":"no_connection"}`, sandbox.ErrNoConnection},
		{http.StatusConflict, `{"error":"toolchain_not_installed"}`, sandbox.ErrToolchainNotInstalled},
		{http.StatusBadRequest, `{"message":"bad sql"}`, sandbox.ErrBadRequest},
		{http.StatusBadRequest, `{}`, sandbox.ErrBadRequest},
		{http.StatusPreconditionFailed, `{"error":"other"}`, sandbox.ErrFailed},
		{http.StatusBadGateway, `{"error":"sandbox_egress_unavailable"}`, sandbox.ErrEgressUnavailable},
		{http.StatusBadGateway, `{"error":"toolchain_checksum_mismatch"}`, sandbox.ErrToolchainChecksum},
		{http.StatusBadGateway, `{"error":"toolchain_download_failed"}`, sandbox.ErrToolchainDownload},
		{http.StatusBadGateway, `{"error":"other"}`, sandbox.ErrFailed},
		{http.StatusInternalServerError, `boom`, sandbox.ErrFailed},
	}

	var curCode int
	var curBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/v1/runtime/p1/proxy") {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(r.URL.Path + ":" + r.Header.Get("Cookie")))
			return
		}
		if r.URL.Path == "/v1/video/render" {
			w.WriteHeader(curCode)
			_, _ = w.Write([]byte(curBody))
			return
		}
		w.WriteHeader(curCode)
		_, _ = w.Write([]byte(curBody))
	}))
	defer srv.Close()

	c := sandbox.New(srv.URL, "", token)
	ctx := context.Background()

	for _, tc := range cases {
		curCode, curBody = tc.code, tc.body
		if _, err := c.List(ctx); !errors.Is(err, tc.want) {
			t.Errorf("code=%d body=%q: got %v, want %v", tc.code, tc.body, err, tc.want)
		}
		if _, err := c.InstallToolchain(ctx, "nodejs"); !errors.Is(err, tc.want) {
			t.Errorf("InstallToolchain code=%d: got %v, want %v", tc.code, err, tc.want)
		}
		if _, err := c.VerifyToolchain(ctx, "nodejs", nil, nil); !errors.Is(err, tc.want) {
			t.Errorf("VerifyToolchain code=%d: got %v, want %v", tc.code, err, tc.want)
		}
		if _, err := c.RunToolchainTests(ctx, "nodejs", nil, ""); !errors.Is(err, tc.want) {
			t.Errorf("RunToolchainTests code=%d: got %v, want %v", tc.code, err, tc.want)
		}
		if _, err := c.StopRuntime(ctx, "p1"); !errors.Is(err, tc.want) {
			t.Errorf("StopRuntime code=%d: got %v, want %v", tc.code, err, tc.want)
		}
		if _, err := c.RuntimeStatus(ctx, "p1"); !errors.Is(err, tc.want) {
			t.Errorf("RuntimeStatus code=%d: got %v, want %v", tc.code, err, tc.want)
		}
		if _, err := c.ListRuntimeStatuses(ctx); !errors.Is(err, tc.want) {
			t.Errorf("ListRuntimeStatuses code=%d: got %v, want %v", tc.code, err, tc.want)
		}
		if _, err := c.Readiness(ctx); !errors.Is(err, tc.want) {
			t.Errorf("Readiness code=%d: got %v, want %v", tc.code, err, tc.want)
		}
	}

	// RenderVideo error cases + not configured
	if _, err := sandbox.New("", "", "").RenderVideo(ctx, sandbox.VideoRenderRequest{}); !errors.Is(err, sandbox.ErrNotConfigured) {
		t.Fatalf("expected ErrNotConfigured, got %v", err)
	}
	if _, err := sandbox.New(srv.URL, "", "").RenderVideo(ctx, sandbox.VideoRenderRequest{}); !errors.Is(err, sandbox.ErrNotConfigured) {
		t.Fatalf("expected ErrNotConfigured on missing token, got %v", err)
	}
	curCode, curBody = http.StatusConflict, ""
	if _, err := c.RenderVideo(ctx, sandbox.VideoRenderRequest{}); !errors.Is(err, sandbox.ErrToolchainNotInstalled) {
		t.Fatalf("expected ErrToolchainNotInstalled, got %v", err)
	}
	curCode, curBody = http.StatusBadRequest, "invalid html"
	if _, err := c.RenderVideo(ctx, sandbox.VideoRenderRequest{}); err == nil || err.Error() != "invalid html" {
		t.Fatalf("expected error message, got %v", err)
	}
	curCode, curBody = http.StatusInternalServerError, ""
	if _, err := c.RenderVideo(ctx, sandbox.VideoRenderRequest{}); !errors.Is(err, sandbox.ErrFailed) {
		t.Fatalf("expected ErrFailed, got %v", err)
	}

	// ProxyRuntime edge cases: no base, no token, relative tailPath without leading slash, Connection: Cookie
	if _, err := sandbox.New("", "", "").ProxyRuntime(ctx, "p1", http.MethodGet, "x", "", nil, nil); !errors.Is(err, sandbox.ErrNotConfigured) {
		t.Fatal("expected ErrNotConfigured")
	}
	if _, err := sandbox.New(srv.URL, "", "").ProxyRuntime(ctx, "p1", http.MethodGet, "x", "", nil, nil); !errors.Is(err, sandbox.ErrNotConfigured) {
		t.Fatal("expected ErrNotConfigured")
	}
	resp, err := c.ProxyRuntime(ctx, "p1", http.MethodPost, "health", "q=1", http.Header{
		"Connection": {"Cookie"},
		"Cookie":     {"app=1"},
	}, []byte(`{"ok":true}`))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if string(raw) != "/v1/runtime/p1/proxy/health:" {
		t.Fatalf("unexpected proxy output: %q", string(raw))
	}

	// Normal cookie forwarding strips mawam_* and keeps app cookies
	resp2, err := c.ProxyRuntime(ctx, "p1", http.MethodGet, "/ok", "", http.Header{
		"Cookie": {"mawam_session=secret; app_theme=dark"},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	raw2, _ := io.ReadAll(resp2.Body)
	_ = resp2.Body.Close()
	if !strings.Contains(string(raw2), "app_theme=dark") || strings.Contains(string(raw2), "mawam_session") {
		t.Fatalf("unexpected filtered cookies: %q", string(raw2))
	}

	// Invalid HTTP method triggers request creation error
	if _, err := c.ProxyRuntime(ctx, "p1", "BAD METHOD\n", "/x", "", nil, nil); err == nil {
		t.Fatal("invalid HTTP method must fail")
	}

	// Closed server triggers ErrUnavailable on RenderVideo
	srv.Close()
	if _, err := c.RenderVideo(ctx, sandbox.VideoRenderRequest{HTML: "<div></div>"}); !errors.Is(err, sandbox.ErrUnavailable) {
		t.Fatalf("closed server RenderVideo: got %v, want ErrUnavailable", err)
	}

	// ListToolchains error branch (unconfigured)
	if _, err := sandbox.New("", "", "").ListToolchains(ctx); !errors.Is(err, sandbox.ErrNotConfigured) {
		t.Fatalf("expected ErrNotConfigured on ListToolchains, got %v", err)
	}

	// Invalid base URL triggers http.NewRequestWithContext error in do and RenderVideo
	badBase := sandbox.New("http://[::1]:bad", "", "tok")
	if _, err := badBase.ListToolchains(ctx); err == nil {
		t.Fatal("expected URL error in do")
	}
	if _, err := badBase.RenderVideo(ctx, sandbox.VideoRenderRequest{HTML: "<div></div>"}); err == nil {
		t.Fatal("expected URL error in RenderVideo")
	}

	// Cookie header with no valid cookies triggers len(parsed) == 0 branch
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(r.Header.Get("Cookie")))
	}))
	defer srv2.Close()
	c2 := sandbox.New(srv2.URL, "", "tok")
	resp3, err := c2.ProxyRuntime(ctx, "p1", http.MethodGet, "/empty-cookie", "", http.Header{
		"Cookie": {""},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp3.Body.Close()

	_ = projectdb.ActionTable
}
