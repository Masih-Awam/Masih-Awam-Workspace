package httpapi_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"

	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
)

// mp4Bytes is the start of an MP4 file (a `ftyp` box) padded to size bytes.
func mp4Bytes(size int) []byte {
	head := []byte{0, 0, 0, 0x18, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm', 0, 0, 2, 0, 'i', 's', 'o', 'm', 'm', 'p', '4', '1'}
	return append(head, make([]byte, size-len(head))...)
}

func webmBytes() []byte { return append([]byte{0x1a, 0x45, 0xdf, 0xa3}, make([]byte, 64)...) }
func glbBytes() []byte  { return append([]byte("glTF\x02\x00\x00\x00"), make([]byte, 64)...) }

const gltfJSON = `{"asset":{"version":"2.0"},"scenes":[{"nodes":[]}]}`

type mediaUpload struct {
	e *env
	t *testing.T
}

func newMediaUpload(t *testing.T, projectID string) mediaUpload {
	t.Helper()
	e := newEnv(t, httpapi.Options{ProjectsDir: t.TempDir()})
	e.signedIn()
	created := e.apiCall("POST", "/api/v1/projects", sampleProjectJSON(projectID, "Media App", "frontend", "react", "", ""), map[string]string{"Origin": issuer})
	if created.StatusCode != 201 {
		t.Fatalf("create project: %d %s", created.StatusCode, readBody(created))
	}
	return mediaUpload{e: e, t: t}
}

// upload sends one file with the claimed content type ("" sends none) and returns the response.
func (m mediaUpload) upload(projectID, fileName, claimed string, data []byte) *http.Response {
	m.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", `form-data; name="file"; filename="`+fileName+`"`)
	if claimed != "" {
		h.Set("Content-Type", claimed)
	}
	fw, err := mw.CreatePart(h)
	if err != nil {
		m.t.Fatal(err)
	}
	_, _ = fw.Write(data)
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/projects/"+projectID+"/assets", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Origin", issuer)
	for k, v := range m.e.jar {
		req.AddCookie(&http.Cookie{Name: k, Value: v})
	}
	resp, err := m.e.app.Test(req, -1)
	if err != nil {
		m.t.Fatal(err)
	}
	return resp
}

func TestProjectAssetsAcceptVideoAndModels(t *testing.T) {
	m := newMediaUpload(t, "proj-media")
	cases := []struct {
		name, file, claimed string
		data                []byte
		wantMime            string
	}{
		{"mp4", "hero.mp4", "video/mp4", mp4Bytes(2048), "video/mp4"},
		{"webm", "loop.webm", "video/webm", webmBytes(), "video/webm"},
		{"glb", "bag.glb", "model/gltf-binary", glbBytes(), "model/gltf-binary"},
		{"gltf", "bag.gltf", "model/gltf+json", []byte(gltfJSON), "model/gltf+json"},
		// Browsers often send a plain binary type for these: the content decides.
		{"mp4 sent as octet-stream", "hero2.mp4", "application/octet-stream", mp4Bytes(2048), "video/mp4"},
		{"glb sent as octet-stream", "bag2.glb", "application/octet-stream", glbBytes(), "model/gltf-binary"},
		{"gltf sent as text", "bag2.gltf", "text/plain", []byte(gltfJSON), "model/gltf+json"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resp := m.upload("proj-media", c.file, c.claimed, c.data)
			body := readBody(resp)
			if resp.StatusCode != 201 {
				t.Fatalf("upload: %d %s", resp.StatusCode, body)
			}
			var meta struct {
				MimeType string `json:"mimeType"`
				FileName string `json:"fileName"`
				URL      string `json:"url"`
			}
			if err := json.Unmarshal([]byte(body), &meta); err != nil {
				t.Fatal(err)
			}
			if meta.MimeType != c.wantMime || meta.FileName != c.file {
				t.Errorf("got %+v, want mime %s and file %s", meta, c.wantMime, c.file)
			}
		})
	}
}

func TestProjectAssetsRefuseDisguisedVideoAndModels(t *testing.T) {
	m := newMediaUpload(t, "proj-media-sec")
	refused := []struct {
		name, file, claimed string
		data                []byte
	}{
		{"html as mp4", "a.mp4", "video/mp4", []byte("<html><script>alert(1)</script></html>")},
		{"random bytes as mp4", "a.mp4", "video/mp4", bytes.Repeat([]byte{7}, 200)},
		{"an mp4 claiming to be webm", "a.webm", "video/webm", mp4Bytes(2048)},
		{"text as glb", "a.glb", "model/gltf-binary", []byte("just text")},
		{"an executable as glb", "a.glb", "model/gltf-binary", append([]byte("\x7fELF"), make([]byte, 64)...)},
		{"script as gltf", "a.gltf", "model/gltf+json", []byte("<script>1</script>")},
		{"another video type", "a.avi", "video/x-msvideo", mp4Bytes(2048)},
		{"another model type", "a.obj", "model/obj", []byte("v 0 0 0")},
	}
	for _, c := range refused {
		t.Run(c.name, func(t *testing.T) {
			resp := m.upload("proj-media-sec", c.file, c.claimed, c.data)
			if resp.StatusCode != 415 {
				t.Fatalf("got %d %s, want 415", resp.StatusCode, readBody(resp))
			}
		})
	}
}

func TestProjectAssetsLimitsDifferForVideoAndImages(t *testing.T) {
	m := newMediaUpload(t, "proj-media-size")

	// An image over 15 MiB is refused, naming the limit.
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 16<<20)...)
	resp := m.upload("proj-media-size", "big.png", "image/png", png)
	if resp.StatusCode != 413 || !strings.Contains(readBody(resp), "15 MiB") {
		t.Errorf("a 16 MiB image: got %d, want 413 naming 15 MiB", resp.StatusCode)
	}

	// A video of the same size is fine.
	resp = m.upload("proj-media-size", "ok.mp4", "video/mp4", mp4Bytes(16<<20))
	if resp.StatusCode != 201 {
		t.Errorf("a 16 MiB video: got %d %s, want 201", resp.StatusCode, readBody(resp))
	}

	// A video over 64 MiB is refused, naming its limit.
	resp = m.upload("proj-media-size", "huge.mp4", "video/mp4", mp4Bytes(65<<20))
	if resp.StatusCode != 413 || !strings.Contains(readBody(resp), "64 MiB") {
		t.Errorf("a 65 MiB video: got %d, want 413 naming 64 MiB", resp.StatusCode)
	}
}

func TestProjectAssetVideoIsServedWithItsTypeAndByteRanges(t *testing.T) {
	m := newMediaUpload(t, "proj-media-serve")
	resp := m.upload("proj-media-serve", "hero.mp4", "video/mp4", mp4Bytes(4096))
	var meta struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal([]byte(readBody(resp)), &meta); err != nil || meta.URL == "" {
		t.Fatalf("upload meta: %v", err)
	}
	got := m.e.apiCall("GET", meta.URL, "", nil)
	if got.StatusCode != 200 || got.Header.Get("Content-Type") != "video/mp4" {
		t.Errorf("GET: %d %q, want 200 video/mp4", got.StatusCode, got.Header.Get("Content-Type"))
	}
	// A browser seeks in a video with byte ranges; Safari will not play one without them.
	ranged := m.e.apiCall("GET", meta.URL, "", map[string]string{"Range": "bytes=0-99"})
	if ranged.StatusCode != 206 || ranged.Header.Get("Content-Range") == "" {
		t.Errorf("Range GET: %d %q, want 206 with Content-Range", ranged.StatusCode, ranged.Header.Get("Content-Range"))
	}
}
