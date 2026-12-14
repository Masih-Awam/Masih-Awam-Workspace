package httpapi_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
)

const chunk = 2 << 20 // the size of a piece the server announces

type chunked struct {
	t    *testing.T
	e    *env
	dir  string
	proj string
	host string // the app on a real socket: streaming bodies behave differently from the in-memory test client
}

func newChunked(t *testing.T, proj string) chunked {
	t.Helper()
	dir := t.TempDir()
	e := newEnv(t, httpapi.Options{ProjectsDir: dir})
	e.signedIn()
	if r := e.apiCall("POST", "/api/v1/projects", sampleProjectJSON(proj, "Chunked", "frontend", "react", "", ""), map[string]string{"Origin": issuer}); r.StatusCode != 201 {
		t.Fatalf("create project: %d", r.StatusCode)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = e.app.Listener(ln) }()
	time.Sleep(150 * time.Millisecond)
	return chunked{t: t, e: e, dir: dir, proj: proj, host: "http://" + ln.Addr().String()}
}

func (c chunked) base() string { return "/api/v1/projects/" + c.proj + "/assets/uploads" }

func (c chunked) do(method, path string, body []byte, hdr map[string]string) *http.Response {
	c.t.Helper()
	req, err := http.NewRequest(method, c.host+path, bytes.NewReader(body))
	if err != nil {
		c.t.Fatal(err)
	}
	req.Header.Set("Origin", issuer)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	for k, v := range c.e.jar {
		req.AddCookie(&http.Cookie{Name: k, Value: v})
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	resp.Body = io.NopCloser(bytes.NewReader(raw))
	return resp
}

type session struct {
	ID        string `json:"id"`
	Offset    int64  `json:"offset"`
	Size      int64  `json:"size"`
	ChunkSize int    `json:"chunkSize"`
}

func (c chunked) start(fileName, mimeType string, size int) (*http.Response, session) {
	c.t.Helper()
	body, _ := json.Marshal(map[string]any{"fileName": fileName, "mimeType": mimeType, "size": size})
	resp := c.do("POST", c.base(), body, map[string]string{"Content-Type": "application/json"})
	var s session
	raw, _ := io.ReadAll(resp.Body)
	_ = json.Unmarshal(raw, &s)
	resp.Body = io.NopCloser(bytes.NewReader(raw))
	return resp, s
}

func (c chunked) piece(id string, offset int64, data []byte) *http.Response {
	c.t.Helper()
	return c.do("PATCH", c.base()+"/"+id, data, map[string]string{"Content-Type": "application/offset+octet-stream", "Upload-Offset": strconv.FormatInt(offset, 10)})
}

func (c chunked) offset(id string) (int, string) {
	c.t.Helper()
	resp := c.do("HEAD", c.base()+"/"+id, nil, nil)
	return resp.StatusCode, resp.Header.Get("Upload-Offset")
}

// send uploads a whole file in pieces and returns the last answer.
func (c chunked) send(id string, data []byte) *http.Response {
	c.t.Helper()
	var last *http.Response
	for off := 0; off < len(data); off += chunk {
		end := min(off+chunk, len(data))
		last = c.piece(id, int64(off), data[off:end])
	}
	return last
}

func TestChunkedUploadStoresAFileOfSeveralPieces(t *testing.T) {
	c := newChunked(t, "proj-chunk")
	data := mp4Bytes(5<<20 + 123) // three pieces
	resp, s := c.start("hero.mp4", "video/mp4", len(data))
	if resp.StatusCode != 201 || s.ID == "" || s.ChunkSize != chunk || s.Offset != 0 || resp.Header.Get("Location") == "" {
		t.Fatalf("start: %d %+v", resp.StatusCode, s)
	}
	// Pieces before the last answer 204 with the new offset.
	r1 := c.piece(s.ID, 0, data[:chunk])
	if r1.StatusCode != 204 || r1.Header.Get("Upload-Offset") != strconv.Itoa(chunk) {
		t.Fatalf("piece 1: %d offset %q", r1.StatusCode, r1.Header.Get("Upload-Offset"))
	}
	if code, off := c.offset(s.ID); code != 204 || off != strconv.Itoa(chunk) {
		t.Fatalf("HEAD: %d offset %q", code, off)
	}
	_ = c.piece(s.ID, chunk, data[chunk:2*chunk])
	last := c.piece(s.ID, 2*chunk, data[2*chunk:])
	body := readBody(last)
	if last.StatusCode != 201 {
		t.Fatalf("last piece: %d %s", last.StatusCode, body)
	}
	var meta struct {
		StorageKey string `json:"storageKey"`
		MimeType   string `json:"mimeType"`
		Size       int64  `json:"size"`
		URL        string `json:"url"`
	}
	if err := json.Unmarshal([]byte(body), &meta); err != nil || meta.MimeType != "video/mp4" || meta.Size != int64(len(data)) || !strings.HasSuffix(meta.StorageKey, "hero.mp4") {
		t.Fatalf("meta %+v %v", meta, err)
	}
	// What is stored is exactly what was sent, and no half-finished files are left behind.
	got, err := os.ReadFile(filepath.Join(c.dir, "proj-chunk", "assets", meta.StorageKey))
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("stored file differs (%v)", err)
	}
	left, _ := filepath.Glob(filepath.Join(c.dir, "proj-chunk", "assets", ".upload-*"))
	if len(left) != 0 {
		t.Errorf("leftover session files: %v", left)
	}
	if code, _ := c.offset(s.ID); code != 404 {
		t.Errorf("a finished upload should be gone, HEAD gave %d", code)
	}
	// And it is served like any asset, with byte ranges.
	ranged := c.e.apiCall("GET", meta.URL, "", map[string]string{"Range": "bytes=0-9"})
	if ranged.StatusCode != 206 {
		t.Errorf("served range: %d", ranged.StatusCode)
	}
}

func TestChunkedUploadResumesAndNeverWritesAPieceTwice(t *testing.T) {
	c := newChunked(t, "proj-resume")
	data := mp4Bytes(3 * chunk)
	_, s := c.start("a.mp4", "video/mp4", len(data))
	_ = c.piece(s.ID, 0, data[:chunk])

	// The answer to piece 1 was lost, so the client sends it again: refused, with where the server is.
	again := c.piece(s.ID, 0, data[:chunk])
	if again.StatusCode != 409 || again.Header.Get("Upload-Offset") != strconv.Itoa(chunk) {
		t.Fatalf("a repeated piece: %d offset %q, want 409 and %d", again.StatusCode, again.Header.Get("Upload-Offset"), chunk)
	}
	// A piece that skips ahead is refused the same way.
	skip := c.piece(s.ID, 2*chunk, data[2*chunk:])
	if skip.StatusCode != 409 {
		t.Fatalf("a piece that skips ahead: %d", skip.StatusCode)
	}
	// The client asks where to continue, and continues.
	_, off := c.offset(s.ID)
	n, _ := strconv.Atoi(off)
	_ = c.piece(s.ID, int64(n), data[n:n+chunk])
	last := c.piece(s.ID, int64(n+chunk), data[n+chunk:])
	if last.StatusCode != 201 {
		t.Fatalf("finish: %d %s", last.StatusCode, readBody(last))
	}
}

func TestChunkedUploadChecksTheFirstPieceAndTheAnnouncedSize(t *testing.T) {
	c := newChunked(t, "proj-check")

	// HTML claiming to be a video: refused at the first piece, and the session is gone.
	_, s := c.start("a.mp4", "video/mp4", 100)
	bad := c.piece(s.ID, 0, bytes.Repeat([]byte("<html>"), 10))
	if bad.StatusCode != 415 {
		t.Errorf("html as video: %d", bad.StatusCode)
	}
	if code, _ := c.offset(s.ID); code != 404 {
		t.Errorf("a refused upload should be forgotten, HEAD gave %d", code)
	}

	// More than was announced.
	_, s = c.start("b.mp4", "video/mp4", 200)
	over := c.piece(s.ID, 0, mp4Bytes(300))
	if over.StatusCode != 400 {
		t.Errorf("a piece past the announced size: %d", over.StatusCode)
	}

	// Wrong content type for a piece, no offset, an empty piece.
	if r := c.do("PATCH", c.base()+"/"+s.ID, mp4Bytes(50), map[string]string{"Content-Type": "application/octet-stream", "Upload-Offset": "0"}); r.StatusCode != 415 {
		t.Errorf("wrong content type: %d", r.StatusCode)
	}
	if r := c.do("PATCH", c.base()+"/"+s.ID, mp4Bytes(50), map[string]string{"Content-Type": "application/offset+octet-stream"}); r.StatusCode != 400 {
		t.Errorf("no offset: %d", r.StatusCode)
	}
	if r := c.piece(s.ID, 0, nil); r.StatusCode != 400 {
		t.Errorf("an empty piece: %d", r.StatusCode)
	}
	// A piece bigger than the announced piece size.
	_, big := c.start("c.mp4", "video/mp4", 5*chunk)
	if r := c.piece(big.ID, 0, mp4Bytes(chunk+1)); r.StatusCode != 413 {
		t.Errorf("an oversized piece: %d", r.StatusCode)
	}
}

func TestChunkedUploadLimitsAreTheSameAsForASingleUpload(t *testing.T) {
	c := newChunked(t, "proj-limits")
	over := map[string]struct {
		file, mime string
		size       int
		want       string
	}{
		"a 51 MiB video":  {"v.mp4", "video/mp4", 51 << 20, "50 MiB"},
		"a 16 MiB image":  {"i.png", "image/png", 16 << 20, "15 MiB"},
		"a 51 MiB model":  {"m.glb", "model/gltf-binary", 51 << 20, "50 MiB"},
		"an octet-stream": {"v2.mp4", "application/octet-stream", 51 << 20, "50 MiB"},
	}
	for name, tc := range over {
		resp, _ := c.start(tc.file, tc.mime, tc.size)
		if resp.StatusCode != 413 {
			t.Errorf("%s: %d, want 413", name, resp.StatusCode)
			continue
		}
		var p struct{ Detail string }
		_ = json.Unmarshal([]byte(readBody(resp)), &p)
		if !strings.Contains(p.Detail, tc.want) {
			t.Errorf("%s: detail %q does not name %s", name, p.Detail, tc.want)
		}
	}
	if resp, _ := c.start("v.mp4", "video/mp4", 50<<20); resp.StatusCode != 201 {
		t.Errorf("a 50 MiB video is within the limit: %d", resp.StatusCode)
	}
	if resp, _ := c.start("x.avi", "video/x-msvideo", 1000); resp.StatusCode != 415 {
		t.Errorf("an unsupported type: %d", resp.StatusCode)
	}
	if resp, _ := c.start("", "video/mp4", 10); resp.StatusCode != 400 {
		t.Errorf("no file name: %d", resp.StatusCode)
	}
	if resp, _ := c.start("a.mp4", "video/mp4", 0); resp.StatusCode != 400 {
		t.Errorf("no size: %d", resp.StatusCode)
	}
}

func TestChunkedUploadsAreCappedAndCanBeCancelled(t *testing.T) {
	c := newChunked(t, "proj-cap")
	var ids []string
	for i := 0; i < 4; i++ {
		resp, s := c.start(fmt.Sprintf("f%d.mp4", i), "video/mp4", 1000)
		if resp.StatusCode != 201 {
			t.Fatalf("session %d: %d", i, resp.StatusCode)
		}
		ids = append(ids, s.ID)
	}
	if resp, _ := c.start("f5.mp4", "video/mp4", 1000); resp.StatusCode != 429 {
		t.Errorf("a fifth open upload: %d, want 429", resp.StatusCode)
	}
	if r := c.do("DELETE", c.base()+"/"+ids[0], nil, nil); r.StatusCode != 204 {
		t.Errorf("cancel: %d", r.StatusCode)
	}
	if resp, _ := c.start("f5.mp4", "video/mp4", 1000); resp.StatusCode != 201 {
		t.Errorf("after one was cancelled: %d", resp.StatusCode)
	}
	if r := c.do("DELETE", c.base()+"/not-an-id", nil, nil); r.StatusCode != 204 {
		t.Errorf("cancelling something unknown is not an error: %d", r.StatusCode)
	}
}

func TestChunkedUploadsExpireAndOldOnesAreSwept(t *testing.T) {
	c := newChunked(t, "proj-ttl")
	_, s := c.start("a.mp4", "video/mp4", 1000)
	// Make the session two days old.
	metaPath := filepath.Join(c.dir, "proj-ttl", "assets", ".upload-"+s.ID+".json")
	raw, _ := os.ReadFile(metaPath)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	m["createdAt"] = time.Now().Add(-48 * time.Hour).UTC().Format(time.RFC3339)
	old, _ := json.Marshal(m)
	_ = os.WriteFile(metaPath, old, 0o640)
	if code, _ := c.offset(s.ID); code != 404 {
		t.Errorf("an expired upload: %d, want 404", code)
	}
	if _, err := os.Stat(metaPath); err == nil {
		t.Errorf("an expired upload's files should be removed")
	}
}

func TestChunkedUploadNeedsASessionAndTheRightProject(t *testing.T) {
	c := newChunked(t, "proj-auth")
	if r := c.piece("00000000-0000-4000-8000-000000000001", 0, mp4Bytes(50)); r.StatusCode != 404 {
		t.Errorf("an unknown upload: %d", r.StatusCode)
	}
	if r := c.do("HEAD", "/api/v1/projects/proj-auth/assets/uploads/../../x", nil, nil); r.StatusCode == 200 {
		t.Errorf("a path trick answered 200")
	}
	anon := newEnv(t, httpapi.Options{ProjectsDir: t.TempDir()})
	body, _ := json.Marshal(map[string]any{"fileName": "a.mp4", "mimeType": "video/mp4", "size": 10})
	req := httptest.NewRequest("POST", "/api/v1/projects/proj-auth/assets/uploads", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", issuer)
	if resp, err := anon.app.Test(req, -1); err != nil || resp.StatusCode != 401 {
		t.Errorf("without a session: %v %v", resp, err)
	}
}

// TestChunkedUploadOfAFullVideoOverARealSocket sends a whole 50 MiB video in pieces, the size a single request could not
// carry inside its 10 second read timeout.
func TestChunkedUploadOfAFullVideoOverARealSocket(t *testing.T) {
	c := newChunked(t, "proj-wire")
	data := mp4Bytes(50 << 20)
	resp, s := c.start("full.mp4", "video/mp4", len(data))
	if resp.StatusCode != 201 {
		t.Fatalf("start: %d", resp.StatusCode)
	}
	var last *http.Response
	for off := 0; off < len(data); off += s.ChunkSize {
		end := min(off+s.ChunkSize, len(data))
		last = c.piece(s.ID, int64(off), data[off:end])
		if last.StatusCode != 204 && last.StatusCode != 201 {
			t.Fatalf("piece at %d: %d %s", off, last.StatusCode, readBody(last))
		}
	}
	if last.StatusCode != 201 {
		t.Fatalf("the last piece should complete the upload: %d", last.StatusCode)
	}
	var meta struct{ Size int64 }
	_ = json.Unmarshal([]byte(readBody(last)), &meta)
	if meta.Size != int64(len(data)) {
		t.Errorf("size %d, want %d", meta.Size, len(data))
	}
}
