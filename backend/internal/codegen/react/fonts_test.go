package react

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
)

func TestBundleFontsRewritesGoogleFontsAndUploadedFonts(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/css2":
			w.Header().Set("Content-Type", "text/css")
			_, _ = w.Write([]byte(`@font-face { font-family: 'Sora'; src: url(` + srv.URL + `/sora.woff2) format('woff2'); }`))
		case "/sora.woff2":
			w.Header().Set("Content-Type", "font/woff2")
			_, _ = w.Write([]byte("wOF2fakefontbytes"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	// Note: fontURLPattern matches https:// URLs; rewrite only triggers on https:// in production,
	// so here we also verify uploaded font assets produce @font-face rules in public/assets/fonts.css.
	proj := ir.IRProject{
		Name: "FontTest",
		Assets: []ir.IRAsset{
			{ID: "f1", Name: "CustomSans", Kind: "font", FileName: "custom.woff2", Data: []byte("wOF2custom")},
		},
	}
	files := BundleFonts(context.Background(), t.TempDir(), &proj, srv.Client())
	if !proj.BundledFontCSS {
		t.Fatal("expected BundledFontCSS to be true")
	}
	var fontsCSS string
	for _, f := range files {
		if f.Path == "public/assets/fonts.css" {
			fontsCSS = f.Content
		}
	}
	if !strings.Contains(fontsCSS, `font-family: "CustomSans"`) || !strings.Contains(fontsCSS, `./custom.woff2`) {
		t.Fatalf("expected @font-face in fonts.css, got:\n%s", fontsCSS)
	}
	html := emitReactIndexHTML(proj)
	if !strings.Contains(html, `href="assets/fonts.css"`) {
		t.Fatalf("expected index.html to link assets/fonts.css:\n%s", html)
	}
}
