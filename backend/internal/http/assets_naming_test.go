package httpapi_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var pngHead = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00")

func TestStoredFilesAreNamedAndServedByWhatTheyReallyAre(t *testing.T) {
	m := newMediaUpload(t, "proj-names")
	svg := []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"><circle r="5"/></svg>`)
	cases := []struct {
		name, file, claimed string
		data                []byte
		wantFile, wantType  string
	}{
		{"a page's name on an MP4", "a.html", "video/mp4", mp4Bytes(64), "a.mp4", "video/mp4"},
		{"a script's name on a WebM", "x.js", "video/webm", webmBytes(), "x.webm", "video/webm"},
		{"a page's name on a PNG", "p.html", "image/png", pngHead, "p.png", "image/png"},
		{"a double extension", "evil.html.png", "image/png", pngHead, "evil.html.png", "image/png"},
		{"no extension", "noext", "image/png", pngHead, "noext.png", "image/png"},
		{"a model's name on a GLB", "bag.html", "model/gltf-binary", glbBytes(), "bag.glb", "model/gltf-binary"},
		{"JSON keeps its name", "data.json", "application/json", []byte(`{"a":1}`), "data.json", "application/json"},
		{"text gets .txt, whatever it was called", "run.js", "text/plain", []byte("alert(1)"), "run.txt", "text/plain"},
		{"an SVG sent as plain binary", "logo.svg", "application/octet-stream", svg, "logo.svg", "image/svg+xml"},
		{"an SVG sent as an SVG", "logo.html", "image/svg+xml", svg, "logo.svg", "image/svg+xml"},
		{"unknown bytes are opaque", "tool.exe", "application/octet-stream", bytes.Repeat([]byte{7, 3, 9}, 40), "tool.bin", "application/octet-stream"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resp := m.upload("proj-names", c.file, c.claimed, c.data)
			body := readBody(resp)
			if resp.StatusCode != 201 {
				t.Fatalf("upload: %d %s", resp.StatusCode, body)
			}
			var meta struct{ StorageKey, FileName, MimeType, URL string }
			if err := json.Unmarshal([]byte(body), &meta); err != nil {
				t.Fatal(err)
			}
			if meta.FileName != c.wantFile || !strings.HasSuffix(meta.StorageKey, "-"+c.wantFile) {
				t.Errorf("stored as %q (key %q), want %q", meta.FileName, meta.StorageKey, c.wantFile)
			}
			got := m.e.apiCall("GET", meta.URL, "", nil)
			if ct := got.Header.Get("Content-Type"); ct != c.wantType {
				t.Errorf("served as %q, want %q", ct, c.wantType)
			}
			if got.Header.Get("X-Content-Type-Options") != "nosniff" || got.Header.Get("Content-Security-Policy") != "sandbox" || got.Header.Get("Cross-Origin-Resource-Policy") != "same-site" {
				t.Errorf("missing protective headers: %v", got.Header)
			}
		})
	}
}

// A file stored before extensions came from the checked type, or put there by hand, must not be served as a page or a script.
func TestAFileWithAnActiveExtensionIsServedAsOpaqueBytes(t *testing.T) {
	c := newChunked(t, "proj-legacy")
	dir := filepath.Join(c.dir, "proj-legacy", "assets")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	served := map[string]string{
		"old.html": "application/octet-stream", "old.htm": "application/octet-stream", "old.xhtml": "application/octet-stream",
		"old.js": "application/octet-stream", "old.mjs": "application/octet-stream", "old.xml": "application/octet-stream",
		"old.unknown": "application/octet-stream", "old": "application/octet-stream",
		"old.svg": "image/svg+xml", "old.png": "image/png", "old.jpeg": "image/jpeg", "old.mp4": "video/mp4",
		"old.woff2": "font/woff2", "old.glb": "model/gltf-binary", "old.json": "application/json",
	}
	for name := range served {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("<html><script>alert(1)</script></html>"), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	for name, want := range served {
		resp := c.do("GET", "/api/v1/projects/proj-legacy/assets/"+name, nil, nil)
		if resp.StatusCode != 200 {
			t.Errorf("%s: %d", name, resp.StatusCode)
			continue
		}
		if got := resp.Header.Get("Content-Type"); got != want {
			t.Errorf("%s served as %q, want %q", name, got, want)
		}
	}
}

func TestAChunkedUploadIsNamedByItsCheckedTypeToo(t *testing.T) {
	c := newChunked(t, "proj-chunk-name")
	data := mp4Bytes(3 << 20)
	_, s := c.start("page.html", "video/mp4", len(data))
	last := c.send(s.ID, data)
	var meta struct{ StorageKey, FileName string }
	if last.StatusCode != 201 {
		t.Fatalf("last piece: %d", last.StatusCode)
	}
	_ = json.Unmarshal([]byte(readBody(last)), &meta)
	if meta.FileName != "page.mp4" || !strings.HasSuffix(meta.StorageKey, "-page.mp4") {
		t.Errorf("stored as %q (key %q), want page.mp4", meta.FileName, meta.StorageKey)
	}
}
