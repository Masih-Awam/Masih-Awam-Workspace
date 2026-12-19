package react

import (
	"bytes"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
)

func generateFiles(t *testing.T, proj ir.IRProject) map[string]string {
	t.Helper()
	files, err := Generate(proj)
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}
	byPath := map[string]string{}
	for _, f := range files {
		byPath[f.Path] = f.Content
	}
	return byPath
}

func motionProject(script string) ir.IRProject {
	return ir.IRProject{
		ID: "fe-media", Name: "Media FE", Kind: "frontend", StackID: "react", MotionScript: script,
		Screens: []ir.IRScreen{{ID: "s1", Name: "Home", Route: "/", Widgets: []ir.IRWidget{{ID: "w1", Type: "container", Name: "Stage", Props: map[string]string{"domId": "stage"}}}}},
	}
}

func TestMotionScriptLoadsThreeAndItsAddOnsAsOneModuleGraph(t *testing.T) {
	byPath := generateFiles(t, motionProject("libs.gsap.from('.hero', { opacity: 0 });"))

	libs := byPath["public/motion-libs.js"]
	for _, want := range []string{
		"https://cdn.jsdelivr.net/npm/three@0.187.0",
		"`${THREE_BASE}/+esm`",
		"`${THREE_BASE}/examples/jsm/loaders/GLTFLoader.js/+esm`",
		"`${THREE_BASE}/examples/jsm/loaders/DRACOLoader.js/+esm`",
		"`${THREE_BASE}/examples/jsm/controls/OrbitControls.js/+esm`",
		"window.__motionLibs",
	} {
		if !strings.Contains(libs, want) {
			t.Errorf("motion-libs.js is missing %q:\n%s", want, libs)
		}
	}
	index := byPath["index.html"]
	for _, want := range []string{`<script src="motion-libs.js"></script>`, "gsap@3.15.1/dist/gsap.min.js", "gsap@3.15.1/dist/Flip.min.js", "gsap@3.15.1/dist/SplitText.min.js"} {
		if !strings.Contains(index, want) {
			t.Errorf("index.html is missing %q:\n%s", want, index)
		}
	}
	if strings.Contains(index, "three.min.js") {
		t.Errorf("index.html still loads the classic Three.js build, which would be a second copy:\n%s", index)
	}
	// The page script gets the add-ons through libs, and waits for them.
	app := byPath["src/shared/runtime/app.tsx"]
	if !strings.Contains(app, "GLTFLoader") || !strings.Contains(app, "__motionLibs") {
		t.Errorf("the runtime does not hand GLTFLoader and OrbitControls to the script")
	}
}

func TestProjectWithoutMotionScriptLoadsNoLibraries(t *testing.T) {
	byPath := generateFiles(t, motionProject(""))
	if _, ok := byPath["public/motion-libs.js"]; ok {
		t.Errorf("a project without a script should not get motion-libs.js")
	}
	if strings.Contains(byPath["index.html"], "motion-libs.js") || strings.Contains(byPath["index.html"], "cdn.jsdelivr.net") {
		t.Errorf("a project without a script should load nothing from a CDN:\n%s", byPath["index.html"])
	}
	if strings.Contains(byPath["server.mjs"], "https://cdn.jsdelivr.net") {
		t.Errorf("the CSP of a project without a script should not allow the CDN")
	}
}

func TestPublishedServerAllowsMediaAndModelsAndStaysStrict(t *testing.T) {
	server := generateFiles(t, motionProject("1;"))["server.mjs"]
	for _, want := range []string{
		"media-src 'self' blob: https:",
		`".mp4": "video/mp4"`,
		`".webm": "video/webm"`,
		`".glb": "model/gltf-binary"`,
		`".gltf": "model/gltf+json"`,
		"Accept-Ranges",
		"script-src 'self' 'unsafe-eval' 'wasm-unsafe-eval' https://cdn.jsdelivr.net",
	} {
		if !strings.Contains(server, want) {
			t.Errorf("server.mjs is missing %q", want)
		}
	}
	// Nothing else was opened up.
	for _, banned := range []string{"'unsafe-inline' https://cdn", "default-src *", "script-src *", "object-src *"} {
		if strings.Contains(server, banned) {
			t.Errorf("server.mjs CSP contains %q", banned)
		}
	}
	if !strings.Contains(server, "object-src 'none'") || !strings.Contains(server, "default-src 'self'") {
		t.Errorf("server.mjs CSP lost its strict defaults")
	}
}

// TestPublishedServerSeeksInAVideo runs the generated server with Node: a browser (Safari first) plays a video only when the
// server answers byte ranges.
func TestPublishedServerSeeksInAVideo(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	dir := t.TempDir()
	dist := filepath.Join(dir, "dist")
	if err := os.MkdirAll(filepath.Join(dist, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	video := bytes.Repeat([]byte("0123456789"), 1000) // 10,000 bytes
	for name, data := range map[string][]byte{"assets/hero.mp4": video, "assets/bag.glb": []byte("glTF....."), "index.html": []byte("<html></html>")} {
		if err := os.WriteFile(filepath.Join(dist, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "server.mjs"), []byte(generateFiles(t, motionProject("1;"))["server.mjs"]), 0o644); err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()

	cmd := exec.Command("node", "server.mjs")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "PORT="+strconv.Itoa(port), "HOST=127.0.0.1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	base := "http://127.0.0.1:" + strconv.Itoa(port)
	deadline := time.Now().Add(10 * time.Second)
	for {
		if resp, err := http.Get(base + "/healthz"); err == nil {
			_ = resp.Body.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the generated server did not start")
		}
		time.Sleep(50 * time.Millisecond)
	}

	get := func(path, rng string) (*http.Response, []byte) {
		req, _ := http.NewRequest(http.MethodGet, base+path, nil)
		if rng != "" {
			req.Header.Set("Range", rng)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		body, _ := io.ReadAll(resp.Body)
		return resp, body
	}

	resp, body := get("/assets/hero.mp4", "")
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "video/mp4" || resp.Header.Get("Accept-Ranges") != "bytes" || len(body) != 10000 {
		t.Errorf("whole file: %d %q %q %d bytes", resp.StatusCode, resp.Header.Get("Content-Type"), resp.Header.Get("Accept-Ranges"), len(body))
	}
	resp, body = get("/assets/hero.mp4", "bytes=100-199")
	if resp.StatusCode != 206 || resp.Header.Get("Content-Range") != "bytes 100-199/10000" || len(body) != 100 || string(body[:10]) != "0123456789" {
		t.Errorf("range: %d %q %d bytes", resp.StatusCode, resp.Header.Get("Content-Range"), len(body))
	}
	resp, body = get("/assets/hero.mp4", "bytes=9990-")
	if resp.StatusCode != 206 || resp.Header.Get("Content-Range") != "bytes 9990-9999/10000" || len(body) != 10 {
		t.Errorf("open-ended range: %d %q %d bytes", resp.StatusCode, resp.Header.Get("Content-Range"), len(body))
	}
	resp, _ = get("/assets/hero.mp4", "bytes=-500")
	if resp.StatusCode != 206 || resp.Header.Get("Content-Range") != "bytes 9500-9999/10000" {
		t.Errorf("suffix range: %d %q", resp.StatusCode, resp.Header.Get("Content-Range"))
	}
	resp, _ = get("/assets/hero.mp4", "bytes=20000-")
	if resp.StatusCode != 416 || resp.Header.Get("Content-Range") != "bytes */10000" {
		t.Errorf("range past the end: %d %q", resp.StatusCode, resp.Header.Get("Content-Range"))
	}
	resp, _ = get("/assets/bag.glb", "")
	if resp.Header.Get("Content-Type") != "model/gltf-binary" {
		t.Errorf("glb type: %q", resp.Header.Get("Content-Type"))
	}
	csp := resp.Header.Get("Content-Security-Policy")
	if !strings.Contains(csp, "media-src 'self' blob: https:") || !strings.Contains(csp, "connect-src 'self' blob: data:") {
		t.Errorf("CSP: %s", csp)
	}
	resp, body = get("/", "")
	if resp.StatusCode != 200 || string(body) != "<html></html>" {
		t.Errorf("index: %d %q", resp.StatusCode, body)
	}
}
