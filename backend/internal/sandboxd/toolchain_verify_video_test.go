package sandboxd

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/connector/protocol"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func setupFakeVideoToolchain(t *testing.T, ts *ToolchainStore, nodeScript string) {
	t.Helper()
	stateDir := ts.dir
	setupFakeToolchainBin(t, stateDir, true)
	if nodeScript != "" {
		nodePath := filepath.Join(ts.stackDir("nodejs"), "runtime", "bin", "node")
		if err := os.WriteFile(nodePath, []byte(nodeScript), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	vdir := ts.stackDir("video")
	for _, p := range []string{
		filepath.Join(vdir, "node_modules", ".bin"),
		filepath.Join(vdir, "node_modules", "playwright-core"),
		filepath.Join(vdir, "node_modules", "remotion"),
		filepath.Join(vdir, "node_modules", "@remotion", "renderer"),
		filepath.Join(vdir, "node_modules", "@remotion", "compositor-linux-x64-gnu"),
		filepath.Join(vdir, ".browser", "chrome-headless-shell-linux64"),
		filepath.Join(vdir, ".cache"),
		filepath.Join(vdir, "sysroot"),
	} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for rel, body := range map[string]string{
		"node_modules/.bin/remotion":                                   "#!/bin/sh\n",
		"node_modules/playwright-core/package.json":                    `{"name":"playwright-core"}`,
		"node_modules/remotion/package.json":                           `{"version":"4.0.99"}`,
		"node_modules/@remotion/renderer/package.json":                 `{"version":"4.0.99"}`,
		"node_modules/@remotion/compositor-linux-x64-gnu/ffmpeg":       "#!/bin/sh\n",
		"node_modules/@remotion/compositor-linux-x64-gnu/ffprobe":      "#!/bin/sh\n",
		".browser/chrome-headless-shell-linux64/chrome-headless-shell": "#!/bin/sh\n",
		".revision.json": `{"version":"4.0.99","revision":"rev-test","verified":true,"probeVersion":"4.0.99"}`,
	} {
		if err := os.WriteFile(filepath.Join(vdir, filepath.FromSlash(rel)), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	markToolchainInstalled(t, ts, "nodejs", nodeJSVersion)
	markToolchainInstalled(t, ts, "video", "4.0.99")
}

func TestEgressClientHelpersAndChecksum(t *testing.T) {
	safeIPs := []struct {
		ip   net.IP
		safe bool
	}{
		{nil, false},
		{net.ParseIP("127.0.0.1"), false},
		{net.ParseIP("10.0.0.1"), false},
		{net.ParseIP("192.168.1.1"), false},
		{net.ParseIP("172.16.0.1"), false},
		{net.ParseIP("100.64.0.1"), false},
		{net.ParseIP("169.254.169.254"), false},
		{net.ParseIP("0.0.0.0"), false},
		{net.ParseIP("224.0.0.1"), false},
		{net.ParseIP("::1"), false},
		{net.ParseIP("104.20.22.46"), true},
		{net.ParseIP("2606:4700:10::6814:162e"), true},
	}
	for _, tc := range safeIPs {
		if got := isSafePublicIP(tc.ip); got != tc.safe {
			t.Errorf("isSafePublicIP(%v) = %v, want %v", tc.ip, got, tc.safe)
		}
	}

	urlCases := []struct {
		raw  string
		want bool
	}{
		{"http://nodejs.org/dist/a.tar.xz", false},
		{"https://user:pass@nodejs.org/dist/a.tar.xz", false},
		{"https://evil.example.com/dist/a.tar.xz", false},
		{"https://nodejs.org/dist/v26.15.0/node.tar.xz", true},
		{"https://registry.npmjs.org/remotion/latest", true},
	}
	for _, tc := range urlCases {
		err := isAllowedToolchainURL(tc.raw)
		if (err == nil) != tc.want {
			t.Errorf("isAllowedToolchainURL(%q): err=%v, wantOK=%v", tc.raw, err, tc.want)
		}
	}

	c := newToolchainHTTPClient(time.Second)
	req1, _ := http.NewRequest("GET", "https://nodejs.org/", nil)
	if err := c.CheckRedirect(req1, make([]*http.Request, 3)); !errors.Is(err, ErrToolchainEgress) {
		t.Fatalf("expected too many redirects, got %v", err)
	}
	reqBad, _ := http.NewRequest("GET", "https://127.0.0.1/", nil)
	if err := c.CheckRedirect(reqBad, nil); !errors.Is(err, ErrToolchainEgress) {
		t.Fatalf("expected disallowed redirect host, got %v", err)
	}

	// Reviewed Node.js pins are embedded; no checksum manifest is fetched from the download origin.
	tmpArchive := filepath.Join(t.TempDir(), "node.tar.xz")
	payload := []byte("node-binary-archive-bytes")
	if err := os.WriteFile(tmpArchive, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(payload)
	hexSum := hex.EncodeToString(sum[:])
	clientFor := func(fn roundTripFunc) *http.Client { return &http.Client{Transport: fn} }
	ctx := context.Background()
	if err := verifyNodeTarballChecksum(ctx, clientFor(func(*http.Request) (*http.Response, error) { return nil, errors.New("network down") }), "26.15.0", "node.tar.xz", tmpArchive); !errors.Is(err, ErrTrustPinMissing) {
		t.Fatalf("unreviewed version must fail closed with missing trust pin: %v", err)
	}
	if err := verifyNodeTarballChecksum(ctx, clientFor(nil), nodeJSVersion, "other.tar.xz", tmpArchive); !errors.Is(err, ErrTrustPinMissing) {
		t.Fatalf("unreviewed asset must fail closed with missing trust pin: %v", err)
	}
	original := nodeArchivePins["linux/amd64/tar.xz"]
	t.Cleanup(func() { nodeArchivePins["linux/amd64/tar.xz"] = original })
	pin := original
	pin.Name = "node-fixture.tar.xz"
	pin.SHA256 = "zzzz"
	nodeArchivePins["linux/amd64/tar.xz"] = pin
	if err := verifyNodeTarballChecksum(ctx, clientFor(nil), nodeJSVersion, "node-fixture.tar.xz", tmpArchive); !errors.Is(err, ErrInvalidChecksumManifest) {
		t.Fatalf("malformed manifest pin: %v", err)
	}
	pin.SHA256 = strings.Repeat("0", 64)
	nodeArchivePins["linux/amd64/tar.xz"] = pin
	if err := verifyNodeTarballChecksum(ctx, clientFor(nil), nodeJSVersion, "node-fixture.tar.xz", tmpArchive); !errors.Is(err, ErrToolchainChecksum) {
		t.Fatalf("digest mismatch: %v", err)
	}
	pin.SHA256 = hexSum
	nodeArchivePins["linux/amd64/tar.xz"] = pin
	if err := verifyNodeTarballChecksum(ctx, clientFor(nil), nodeJSVersion, "node-fixture.tar.xz", tmpArchive); err != nil {
		t.Fatalf("valid embedded checksum failed: %v", err)
	}
}

func TestVerifyAndBrowserHelpers(t *testing.T) {
	if _, err := cleanRelativePath(""); err == nil {
		t.Fatal("empty path should fail")
	}
	if _, err := cleanRelativePath("/etc/passwd"); err == nil {
		t.Fatal("abs path should fail")
	}
	if _, err := cleanRelativePath("../escape"); err == nil {
		t.Fatal("traversal path should fail")
	}
	if got, err := cleanRelativePath("src/../App.tsx"); err != nil || got != "App.tsx" {
		t.Fatalf("cleanRelativePath: %q, %v", got, err)
	}

	if got := inferToolchainRoot(""); got != "" {
		t.Fatalf("infer empty: %q", got)
	}
	if got := inferToolchainRoot("/opt/node/runtime/bin"); got != "/opt/node" {
		t.Fatalf("infer runtime/bin: %q", got)
	}
	if got := inferToolchainRoot("/usr/local/bin"); got != "/usr/local/bin" {
		t.Fatalf("infer custom: %q", got)
	}
	if got := concreteRoute(""); got != "/" {
		t.Fatalf("concreteRoute empty: %q", got)
	}
	if got := concreteRoute("/users/:id/posts/:postId"); got != "/users/1/posts/1" {
		t.Fatalf("concreteRoute params: %q", got)
	}

	// readCoverageRun & readVitestCases
	tmp := t.TempDir()
	if got := readCoverageRun(filepath.Join(tmp, "missing.json")); got != nil {
		t.Fatalf("expected nil for missing coverage")
	}
	if err := os.WriteFile(filepath.Join(tmp, "bad.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := readCoverageRun(filepath.Join(tmp, "bad.json")); got != nil {
		t.Fatalf("expected nil for bad JSON")
	}
	if c, r := readVitestCases(filepath.Join(tmp, "bad.json")); c != nil || r != nil {
		t.Fatalf("expected nil for bad vitest JSON")
	}

	// runToolStep truncation (>16KB output) and failure with no output
	noisyScript := filepath.Join(tmp, "noisy.sh")
	if err := os.WriteFile(noisyScript, []byte("#!/bin/sh\nyes A | head -c 20000\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	stNoisy := runToolStep(context.Background(), tmp, tmp, "Noisy", noisyScript)
	if !stNoisy.OK || !strings.Contains(stNoisy.Output, "(truncated)") {
		t.Fatalf("expected truncated output: %+v", stNoisy)
	}
	silentFail := filepath.Join(tmp, "fail.sh")
	if err := os.WriteFile(silentFail, []byte("#!/bin/sh\nexit 2\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	stFail := runToolStep(context.Background(), tmp, tmp, "SilentFail", silentFail)
	if stFail.OK || stFail.Output == "" {
		t.Fatalf("expected failed step with exit message: %+v", stFail)
	}

	// Browser check (runBrowserCheck) against fake video & node toolchain
	stateDir := t.TempDir()
	ts, err := NewToolchainStore(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	nodeScript := "#!/bin/sh\necho 'MAWAM_BROWSER_RESULT {\"ok\":true,\"viewports\":[\"1440x900\"],\"routes\":[\"/\",\"/items/1\"],\"errors\":[]}'\nexit 0\n"
	setupFakeVideoToolchain(t, ts, nodeScript)

	res, err := VerifyNodeJS(context.Background(), ts.stackDir("nodejs"), []toolchain.File{
		{Path: "src/App.tsx", Content: "export const App = () => null;\n"},
		{Path: "logo.png", Content: base64.StdEncoding.EncodeToString([]byte("png")), Encoding: "base64"},
	}, ts.verifyOptions("react", []string{"/", "/items/:id", "/"}))
	if err != nil || !res.OK || res.Browser == nil || !res.Browser.OK || res.Coverage == nil {
		t.Fatalf("VerifyNodeJS with browser check: %+v, err=%v", res, err)
	}

	// Failing vite build branch in runBrowserCheck
	if err := os.WriteFile(filepath.Join(ts.stackDir("nodejs"), "node_modules", ".bin", "vite"), []byte("#!/bin/sh\necho 'vite err'\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	steps, check := runBrowserCheck(context.Background(), t.TempDir(), ts.stackDir("nodejs"), ts.stackDir("video"), []string{"/"}, false)
	if len(steps) != 1 || steps[0].OK || check != nil {
		t.Fatalf("expected failed vite step, got %+v, %+v", steps, check)
	}
}

func TestVideoRenderHTTP(t *testing.T) {
	stateDir := t.TempDir()
	ts, err := NewToolchainStore(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	d := New(Config{Token: token}, nil, nil)
	d.SetToolchains(ts)
	h := d.Handler()

	postVideo := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/v1/video/render", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// Not installed
	if rec := postVideo(`{"html":"<h1>hi</h1>"}`); rec.Code != http.StatusConflict {
		t.Fatalf("video not installed: %d", rec.Code)
	}

	// Fake node script that inspects VIDEO_FORMAT & creates out.mp4 or out.webm
	nodeScript := `#!/bin/sh
if [ "$VIDEO_FORMAT" = "webm-alpha" ]; then
  printf 'webmdata' > "$JOB_DIR/out.webm"
else
  printf 'mp4data' > "$JOB_DIR/out.mp4"
fi
exit 0
`
	setupFakeVideoToolchain(t, ts, nodeScript)

	// Validation branches
	if rec := postVideo("{bad"); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid json: %d", rec.Code)
	}
	if rec := postVideo(`{"html":"<h1>x</h1>","format":"avi"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid format: %d", rec.Code)
	}
	if rec := postVideo(`{}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("html required: %d", rec.Code)
	}
	if rec := postVideo(`{"scenes":[{"html":"   "}]}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("whitespace scene html: %d", rec.Code)
	}
	manyScenes := strings.Repeat(`{"html":"<p>a</p>","durationS":1},`, 31)
	if rec := postVideo(`{"scenes":[` + strings.TrimSuffix(manyScenes, ",") + `]}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("too many scenes: %d", rec.Code)
	}
	if rec := postVideo(`{"html":"<p>a</p>","audioBase64":"AAAA","audioExt":".exe"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid audio ext: %d", rec.Code)
	}
	if rec := postVideo(`{"html":"<p>a</p>","audioBase64":"!!!","audioExt":".mp3"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid audio base64: %d", rec.Code)
	}

	// Valid mp4 with dimension & fps clamping + valid audio
	audioB64 := base64.StdEncoding.EncodeToString([]byte("mp3"))
	if rec := postVideo(`{"html":"<h1>Hi</h1>","width":101,"height":2501,"fps":5,"durationS":999,"audioBase64":"` + audioB64 + `","audioExt":".mp3"}`); rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "video/mp4" {
		t.Fatalf("mp4 render: %d %s", rec.Code, rec.Body.String())
	}

	// Valid webm-alpha with FPS > 60 clamp
	if rec := postVideo(`{"scenes":[{"html":"<h1>S1</h1>","durationS":-1}],"format":"webm-alpha","width":2000,"height":100,"fps":120}`); rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "video/webm" {
		t.Fatalf("webm render: %d %s", rec.Code, rec.Body.String())
	}

	// Missing output file from node
	nodePath := filepath.Join(ts.stackDir("nodejs"), "runtime", "bin", "node")
	if err := os.WriteFile(nodePath, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if rec := postVideo(`{"html":"<h1>Hi</h1>"}`); rec.Code != http.StatusInternalServerError {
		t.Fatalf("missing output video: %d", rec.Code)
	}
	// Failing node script
	if err := os.WriteFile(nodePath, []byte("#!/bin/sh\necho 'boom' >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if rec := postVideo(`{"html":"<h1>Hi</h1>"}`); rec.Code != http.StatusInternalServerError {
		t.Fatalf("node exit 1: %d", rec.Code)
	}
}

func TestToolchainStoreAndRuntimeEdgeBranches(t *testing.T) {
	stateDir := t.TempDir()
	ts, err := NewToolchainStore(stateDir)
	if err != nil {
		t.Fatal(err)
	}

	// Damaged state JSON
	if err := os.WriteFile(ts.statePath(), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if ts.IsInstalled("nodejs") {
		t.Fatal("damaged state should report not installed")
	}
	if _, err := ts.RuntimeDir("nodejs"); err == nil {
		t.Fatal("RuntimeDir should fail on damaged state")
	}
	_ = os.Remove(ts.statePath())

	if _, err := ts.RuntimeDir("unknown"); !errors.Is(err, ErrUnknownToolchain) {
		t.Fatalf("expected ErrUnknownToolchain, got %v", err)
	}
	if _, err := ts.RuntimeDir("html"); !errors.Is(err, ErrToolchainNotInstalled) {
		t.Fatalf("expected ErrToolchainNotInstalled for html, got %v", err)
	}
	if err := ts.EnsureFrontendPackages(context.Background()); !errors.Is(err, ErrToolchainNotInstalled) {
		t.Fatalf("EnsureFrontendPackages without nodejs: %v", err)
	}

	setupFakeVideoToolchain(t, ts, "")
	if !ts.IsInstalled("video") {
		t.Fatal("expected video installed")
	}
	if err := ts.EnsureFrontendPackages(context.Background()); err != nil {
		t.Fatalf("EnsureFrontendPackages already present: %v", err)
	}

	// mergeDirNoClobber + allExist
	src := t.TempDir()
	dst := t.TempDir()
	if err := os.MkdirAll(filepath.Join(src, "pkg", "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "pkg", "nested", "a.txt"), []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("a.txt", filepath.Join(src, "pkg", "nested", "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dst, "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, "pkg", "keep.txt"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := mergeDirNoClobber(src, dst); err != nil {
		t.Fatalf("mergeDirNoClobber: %v", err)
	}
	if !allExist(filepath.Join(dst, "pkg", "keep.txt"), filepath.Join(dst, "pkg", "nested", "a.txt")) {
		t.Fatal("expected merged files to exist")
	}
	if allExist(filepath.Join(dst, "does-not-exist")) {
		t.Fatal("allExist should return false on missing file")
	}

	// videoSysroot helpers
	if got := videoSysrootLDLibraryPath("/srv/sys"); !strings.Contains(got, "/srv/sys/usr/lib") {
		t.Fatalf("videoSysrootLDLibraryPath: %q", got)
	}
	if got := videoSysrootFontEnv("/srv/sys"); len(got) != 2 || !strings.Contains(got[1], "/srv/sys") {
		t.Fatalf("videoSysrootFontEnv: %v", got)
	}

	// resolveTargetVersion always returns the reviewed catalog target, never a floating remote version.
	if got := ts.resolveTargetVersion(context.Background(), "nodejs", toolchainCatalog["nodejs"]); got != nodeJSVersion {
		t.Fatalf("target version: %q", got)
	}

	// RuntimeManager helpers: appendLog, ListStatuses, Start/launchProcess/Stop, resolveReactPublicEnv
	mp := &managedProcess{}
	mp.appendLog("")
	for i := 0; i < maxRuntimeLogs+10; i++ {
		mp.appendLog("line")
	}
	if len(mp.logs) != maxRuntimeLogs {
		t.Fatalf("expected capped logs %d, got %d", maxRuntimeLogs, len(mp.logs))
	}

	t.Setenv("RUNTIME_BIND_HOST", "127.0.0.2")
	if got := runtimeBindHost(); got != "127.0.0.2" {
		t.Fatalf("RUNTIME_BIND_HOST: %q", got)
	}
	t.Setenv("RUNTIME_BIND_HOST", "")
	t.Setenv("BIND_HOST", "127.0.0.3")
	if got := runtimeBindHost(); got != "127.0.0.3" {
		t.Fatalf("BIND_HOST: %q", got)
	}

	pub := resolveReactPublicEnv(toolchain.RuntimeStartRequest{
		Env:       map[string]string{"SECRET": "x"},
		PublicEnv: map[string]string{"VITE_API": "https://api.example"},
	})
	if pub["VITE_API"] != "https://api.example" || pub["SECRET"] != "" {
		t.Fatalf("resolveReactPublicEnv: %+v", pub)
	}

	rm := NewRuntimeManager()
	if _, err := rm.Start(context.Background(), "p1", ts.stackDir("nodejs"), toolchain.RuntimeStartRequest{
		Stack: "ruby",
		Files: []toolchain.File{{Path: "a.rb", Content: "puts 1"}},
	}); err == nil {
		t.Fatal("unsupported stack should fail")
	}

	// Test launchProcess / Start cancellation & immediate exit
	cCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := rm.Start(cCtx, "p1", ts.stackDir("nodejs"), toolchain.RuntimeStartRequest{
		Stack: "html",
		Files: []toolchain.File{{Path: "server.mjs", Content: "process.exit(0);"}},
	}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	// Start a short-lived process that exits before listening
	work := t.TempDir()
	if !DetectCapabilities().RuntimeEgressIsolation {
		t.Skip("runtime egress isolation is disabled on this platform until native enforcement verification")
	}
	st, err := rm.launchProcess("p-exit", 1, "nodejs", work, 19999, exec.Command("sh", "-c", "echo bye; exit 1"), DefaultRuntimeLimits())
	if err != nil {
		t.Fatalf("launchProcess exited process: %v", err)
	}
	if st.Running || st.Error == "" {
		t.Fatalf("expected stopped status with error, got %+v", st)
	}
	if sts := rm.ListStatuses(); len(sts) != 1 {
		t.Fatalf("ListStatuses: %+v", sts)
	}

	// Start a process that listens via nc / python / sh or go test? Use node if installed on host!
	if nodeExe, err := exec.LookPath("node"); err == nil {
		port, _ := allocateFreePort()
		srvCmd := exec.Command(nodeExe, "-e", "require('http').createServer((q,s)=>s.end('ok')).listen(process.env.P)")
		srvCmd.Env = []string{"P=" + strings.TrimSpace(string(rune('0')))} // overwrite cleanly below
		srvCmd.Env = []string{"P=" + fmtInt(port)}
		st2, err := rm.launchProcess("p-live", 2, "nodejs", t.TempDir(), port, srvCmd, DefaultRuntimeLimits())
		if err != nil || !st2.Running {
			t.Fatalf("launchProcess live node: %+v, err=%v", st2, err)
		}
		stopped := rm.Stop("p-live")
		if stopped.Running {
			t.Fatalf("expected stopped after Stop: %+v", stopped)
		}
	}

	// Connections edge cases + Store builtin / Path
	conns, err := NewConnections(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	saveReq := projectdb.SaveConnection{
		Request: projectdb.Request{Engine: "postgres", Host: "db", Port: 5432, Database: "app", Username: "u", SSL: projectdb.SSL{Mode: "verify-full", CA: "CA", Cert: "C", Key: "K"}},
	}
	saveReq.Password = "secret"
	if _, err := conns.Save("p1", saveReq); err != nil {
		t.Fatal(err)
	}
	// Saving again with blank password & blank certs on same server preserves them
	info, err := conns.Save("p1", projectdb.SaveConnection{
		Request: projectdb.Request{Engine: "postgres", Host: "db", Port: 5432, Database: "app", Username: "u", SSL: projectdb.SSL{Mode: "verify-full"}},
	})
	if err != nil || !info.HasPassword {
		t.Fatalf("preserve password/ssl: %+v, %v", info, err)
	}
	_ = os.WriteFile(filepath.Join(stateDir, "connections", "corrupt.enc"), []byte("short"), 0o600)
	if _, err := conns.Load("corrupt"); err == nil {
		t.Fatal("expected corrupt connection error")
	}

	// Store RunSpec & builtin helpers
	stStore, err := NewStore(t.TempDir(), map[string]Bundled{
		"sqlite": {
			Info:   protocol.Info{Engine: "sqlite", Name: "SQLite", Driver: "sqlite", Version: "1.0.0"},
			Path:   "/bin/true",
			Args:   []string{"_connector", "sqlite"},
			SHA256: mustSHA256(t, "/bin/true"),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := stStore.InstallAllBuiltin(); err != nil {
		t.Fatalf("InstallAllBuiltin: %v", err)
	}
	p, err := stStore.Path("sqlite")
	if err != nil || p != "/bin/true" {
		t.Fatalf("Path: %q, %v", p, err)
	}
	if _, _, err := stStore.RunSpec("missing"); !errors.Is(err, ErrUnknownEngine) {
		t.Fatalf("RunSpec unknown: %v", err)
	}

	// Check empty dir blocking in buildWorkloadEnv
	env := buildWorkloadEnv([]string{"SECRET_TOKEN=bad", "PATH=/bin", "NODE_OPTIONS=--inspect"}, map[string]string{"APP_KEY": "ok", "LD_PRELOAD": "evil"}, 512)
	joined := strings.Join(env, "\n")
	if strings.Contains(joined, "LD_PRELOAD") || !strings.Contains(joined, "APP_KEY=ok") {
		t.Fatalf("unexpected workload env: %s", joined)
	}
	_ = bytes.NewBuffer(nil)
}

func fmtInt(v int) string {
	return string([]byte{
		byte('0' + (v/10000)%10),
		byte('0' + (v/1000)%10),
		byte('0' + (v/100)%10),
		byte('0' + (v/10)%10),
		byte('0' + v%10),
	})
}

func mustSHA256(t *testing.T, p string) string {
	t.Helper()
	sum, err := fileSHA256(p)
	if err != nil {
		t.Fatal(err)
	}
	return sum
}
