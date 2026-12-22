package react

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestBundleFonts(t *testing.T) {
	ctx := context.Background()

	if files := BundleFonts(ctx, "", nil, nil); files != nil {
		t.Fatalf("expected nil for nil project, got %v", files)
	}

	calls := 0
	client := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls++
			u := r.URL.String()
			switch {
			case strings.Contains(u, "fail.css"):
				return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(strings.NewReader("missing"))}, nil
			case strings.Contains(u, "badfont.css"):
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`@font-face { src: url(https://fonts.gstatic.com/broken.woff2); }`))}, nil
			case strings.Contains(u, "broken.woff2"):
				return &http.Response{StatusCode: http.StatusInternalServerError, Body: io.NopCloser(strings.NewReader("err"))}, nil
			case strings.Contains(u, "big.css"):
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(bytes.Repeat([]byte("a"), maxCSSBytes+10)))}, nil
			case strings.Contains(u, "ok.css"):
				css := `@font-face { src: url(https://fonts.gstatic.com/a.woff2); } @font-face { src: url('https://fonts.gstatic.com/b.ttf?v=1'); } @font-face { src: url("https://fonts.gstatic.com/c.bin"); }`
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(css))}, nil
			default:
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("FONTBYTES"))}, nil
			}
		}),
	}

	cacheDir := t.TempDir()
	proj := ir.IRProject{
		FontStylesheets: []string{
			"https://fonts.googleapis.com/ok.css",
			"https://fonts.googleapis.com/fail.css",
			"https://fonts.googleapis.com/badfont.css",
			"https://fonts.googleapis.com/big.css",
		},
		Assets: []ir.IRAsset{
			{Kind: "font", Name: "CustomWoff", FileName: "custom.woff", Data: []byte("WOFF")},
			{Kind: "font", Name: "", FileName: "local.ttf", Data: []byte("TTF")},
			{Kind: "font", Name: "OtfFont", FileName: "face.otf", Data: []byte("OTF")},
			{Kind: "image", Name: "Skip", FileName: "img.png", Data: []byte("PNG")},
		},
	}

	files := BundleFonts(ctx, cacheDir, &proj, client)
	if !proj.BundledFontCSS || len(files) < 4 {
		t.Fatalf("expected bundled font CSS + binary assets, got len=%d bundled=%v", len(files), proj.BundledFontCSS)
	}
	if len(proj.FontStylesheets) != 3 {
		t.Fatalf("expected 3 failed stylesheets kept, got %v", proj.FontStylesheets)
	}

	// Second call with only ok.css hits disk cache (0 additional HTTP calls for ok.css & its fonts)
	before := calls
	proj2 := ir.IRProject{FontStylesheets: []string{"https://fonts.googleapis.com/ok.css"}}
	files2 := BundleFonts(ctx, cacheDir, &proj2, client)
	if len(files2) == 0 || calls != before {
		t.Fatalf("expected disk cache hit with 0 HTTP calls, delta=%d files=%d", calls-before, len(files2))
	}

	// Nil client + no fonts returns nil
	if got := BundleFonts(ctx, "", &ir.IRProject{}, nil); got != nil {
		t.Fatalf("expected nil when no CSS produced, got %+v", got)
	}
}
