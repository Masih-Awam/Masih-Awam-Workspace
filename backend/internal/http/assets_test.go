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

func TestProjectAssetsMultipartUploadServeDelete(t *testing.T) {
	e := newEnv(t, httpapi.Options{ProjectsDir: t.TempDir()})
	e.signedIn()

	createResp := e.apiCall("POST", "/api/v1/projects", sampleProjectJSON("proj-assets", "Assets App", "frontend", "react", "", ""), map[string]string{"Origin": issuer})
	if createResp.StatusCode != 201 {
		t.Fatalf("create project: %d %s", createResp.StatusCode, readBody(createResp))
	}

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", "logo.svg")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><circle cx="5" cy="5" r="5"/></svg>`))
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/projects/proj-assets/assets", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Origin", issuer)
	for k, v := range e.jar {
		req.AddCookie(&http.Cookie{Name: k, Value: v})
	}
	uploadResp, err := e.app.Test(req, -1)
	if err != nil {
		t.Fatal(err)
	}
	if uploadResp.StatusCode != 201 {
		t.Fatalf("upload: %d %s", uploadResp.StatusCode, readBody(uploadResp))
	}

	var meta struct {
		StorageKey string `json:"storageKey"`
		FileName   string `json:"fileName"`
		URL        string `json:"url"`
		Size       int64  `json:"size"`
	}
	if err := json.Unmarshal([]byte(readBody(uploadResp)), &meta); err != nil {
		t.Fatal(err)
	}
	if meta.StorageKey == "" || !strings.HasSuffix(meta.StorageKey, "logo.svg") || meta.Size == 0 {
		t.Fatalf("unexpected upload meta: %+v", meta)
	}

	getResp := e.apiCall("GET", meta.URL, "", nil)
	if getResp.StatusCode != 200 {
		t.Fatalf("get asset: %d %s", getResp.StatusCode, readBody(getResp))
	}
	if getResp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("expected nosniff header, got %q", getResp.Header.Get("X-Content-Type-Options"))
	}
	if getResp.Header.Get("Content-Security-Policy") != "sandbox" {
		t.Errorf("expected sandbox CSP header, got %q", getResp.Header.Get("Content-Security-Policy"))
	}

	// Path traversal must be rejected.
	badResp := e.apiCall("GET", "/api/v1/projects/proj-assets/assets/..%2Fmodel.yaml", "", nil)
	if badResp.StatusCode != 400 {
		t.Errorf("path traversal: %d, want 400", badResp.StatusCode)
	}

	delResp := e.apiCall("DELETE", meta.URL, "", map[string]string{"Origin": issuer})
	if delResp.StatusCode != 204 {
		t.Fatalf("delete asset: %d", delResp.StatusCode)
	}

	afterDel := e.apiCall("GET", meta.URL, "", nil)
	if afterDel.StatusCode != 404 {
		t.Errorf("get after delete: %d, want 404", afterDel.StatusCode)
	}
}

func TestProjectAssetsRejectSpoofedHTMLAndMissingProject(t *testing.T) {
	e := newEnv(t, httpapi.Options{ProjectsDir: t.TempDir()})
	e.signedIn()

	createResp := e.apiCall("POST", "/api/v1/projects", sampleProjectJSON("proj-sec", "Sec App", "frontend", "react", "", ""), map[string]string{"Origin": issuer})
	if createResp.StatusCode != 201 {
		t.Fatalf("create project: %d %s", createResp.StatusCode, readBody(createResp))
	}

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", `form-data; name="file"; filename="evil.png"`)
	h.Set("Content-Type", "image/png")
	fw, err := mw.CreatePart(h)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write([]byte("<html><script>alert(1)</script></html>"))
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/projects/proj-sec/assets", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Origin", issuer)
	for k, v := range e.jar {
		req.AddCookie(&http.Cookie{Name: k, Value: v})
	}
	spoofResp, err := e.app.Test(req, -1)
	if err != nil {
		t.Fatal(err)
	}
	if spoofResp.StatusCode != 415 {
		t.Errorf("spoofed HTML as image/png: got %d, want 415", spoofResp.StatusCode)
	}

	missingGet := e.apiCall("GET", "/api/v1/projects/proj-missing/assets/logo.png", "", nil)
	if missingGet.StatusCode != 404 {
		t.Errorf("missing project GET: got %d, want 404", missingGet.StatusCode)
	}

	missingDel := e.apiCall("DELETE", "/api/v1/projects/proj-missing/assets/logo.png", "", map[string]string{"Origin": issuer})
	if missingDel.StatusCode != 404 {
		t.Errorf("missing project DELETE: got %d, want 404", missingDel.StatusCode)
	}
}
