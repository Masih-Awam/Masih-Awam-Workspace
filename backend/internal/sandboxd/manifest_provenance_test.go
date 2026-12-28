package sandboxd

import (
	"crypto/md5"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var nodeReleaseSignerFingerprints = []string{
	"108F52B48DB57BB0CC439B2997B01419BD92F80A",
	"5BE8A3F6C8A5C01D106C0AD820B1A390B168D356",
	"655F3B5C1FB3FA8D1A0CA6BDE4A7D232B936D2FD",
	"890C08DB8579162FEE0DF9DB8BEAB4DFCF555EF4",
	"A363A499291CBBC940DD62E41F10027AF002F8B0",
	"C82FA3AE1CBEDC6BE46B9360C43CEC45C17AB93C",
	"DD792F5973C6DE52C432CBDAC77ABFA00DDBF2B7",
	"F97B429D4DB00B9643F6A4C645D265CD0412B8B5",
}

func provenanceClient() *http.Client {
	return &http.Client{Timeout: 10 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 5 {
			return http.ErrUseLastResponse
		}
		if req.URL.Scheme != "https" {
			return http.ErrUseLastResponse
		}
		return nil
	}}
}

func provenanceGet(t *testing.T, client *http.Client, method, rawURL string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, rawURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("User-Agent", "mawam-provenance-check")
	if token := strings.TrimSpace(os.Getenv("GITHUB_TOKEN")); token != "" && req.URL.Host == "api.github.com" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, rawURL, err)
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		t.Fatalf("%s %s: status %d", method, rawURL, resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 512<<20))
	_ = resp.Body.Close()
	if err != nil {
		t.Fatalf("read %s: %v", rawURL, err)
	}
	return resp, raw
}

func readJSONFile(t *testing.T, path string, out any) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

func TestReviewedUpstreamManifestProvenance(t *testing.T) {
	if os.Getenv("MAWAM_VERIFY_UPSTREAM_PINS") != "1" {
		t.Skip("set MAWAM_VERIFY_UPSTREAM_PINS=1 to verify reviewed upstream provenance")
	}
	client := provenanceClient()

	// 1. Node.js: signed official SHASUMS256 document with pinned release signer fingerprints.
	nodeBase := "https://nodejs.org/dist/v" + nodeJSVersion + "/"
	_, shasumsRaw := provenanceGet(t, client, http.MethodGet, nodeBase+"SHASUMS256.txt")
	shasums := string(shasumsRaw)
	_, sig := provenanceGet(t, client, http.MethodGet, nodeBase+"SHASUMS256.txt.sig")
	gnupg := filepath.Join(t.TempDir(), "gnupg")
	if err := os.MkdirAll(gnupg, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, fp := range nodeReleaseSignerFingerprints {
		_, key := provenanceGet(t, client, http.MethodGet, "https://raw.githubusercontent.com/nodejs/release-keys/main/keys/"+fp+".asc")
		keyPath := filepath.Join(gnupg, fp+".asc")
		if err := os.WriteFile(keyPath, key, 0o600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("gpg", "--homedir", gnupg, "--batch", "--quiet", "--import", keyPath)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("import Node release key %s: %v %s", fp, err, out)
		}
	}
	msgPath := filepath.Join(gnupg, "SHASUMS256.txt")
	sigPath := filepath.Join(gnupg, "SHASUMS256.txt.sig")
	if err := os.WriteFile(msgPath, []byte(shasums), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sigPath, sig, 0o600); err != nil {
		t.Fatal(err)
	}
	verify := exec.Command("gpg", "--homedir", gnupg, "--batch", "--status-fd", "1", "--verify", sigPath, msgPath)
	statusOut, verifyErr := verify.CombinedOutput()
	if verifyErr != nil {
		t.Fatalf("Node SHASUMS256 signature verification failed: %v\n%s", verifyErr, statusOut)
	}
	approved := false
	for _, fp := range nodeReleaseSignerFingerprints {
		if strings.Contains(string(statusOut), "VALIDSIG "+fp) {
			approved = true
			break
		}
	}
	if !approved {
		t.Fatalf("Node SHASUMS256 signature was not made by a pinned release signer:\n%s", statusOut)
	}
	for key, pin := range nodeArchivePins {
		wantLine := strings.ToLower(pin.SHA256) + "  " + pin.Name
		if !strings.Contains(strings.ToLower(shasums), wantLine) {
			t.Fatalf("Node %s pin %s does not match signed SHASUMS256.txt", key, pin.SHA256)
		}
	}

	// 2. Rust Analyzer: exact GitHub release tag, non-prerelease, published asset names/sizes/digests.
	_, releaseRaw := provenanceGet(t, client, http.MethodGet, "https://api.github.com/repos/rust-lang/rust-analyzer/releases/tags/"+rustAnalyzerReleaseTag)
	var release struct {
		TagName    string `json:"tag_name"`
		Prerelease bool   `json:"prerelease"`
		Assets     []struct {
			Name               string `json:"name"`
			Size               int64  `json:"size"`
			Digest             string `json:"digest"`
			BrowserDownloadURL string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(releaseRaw, &release); err != nil {
		t.Fatalf("invalid Rust release JSON: %v", err)
	}
	if release.TagName != rustAnalyzerReleaseTag || release.Prerelease {
		t.Fatalf("unexpected Rust release tag/prerelease: %+v", release)
	}
	assets := map[string]struct {
		Size   int64
		Digest string
		URL    string
	}{}
	for _, a := range release.Assets {
		assets[a.Name] = struct {
			Size   int64
			Digest string
			URL    string
		}{a.Size, strings.ToLower(a.Digest), a.BrowserDownloadURL}
	}
	for name, pin := range rustAnalyzerAssets {
		a, ok := assets[pin.Name]
		if !ok {
			t.Fatalf("Rust asset %s missing from release %s", pin.Name, rustAnalyzerReleaseTag)
		}
		if a.Size != pin.Size || a.Digest != "sha256:"+strings.ToLower(pin.SHA256) || a.URL != pin.URL {
			t.Fatalf("Rust asset %s mismatch: published=%+v pin=%+v", name, a, pin)
		}
	}

	// 3. gopls: sum.golang.org lookup and generated embed mirror match the checked-in module.
	_, lookupBytes := provenanceGet(t, client, http.MethodGet, "https://sum.golang.org/lookup/golang.org/x/tools/gopls@"+pinnedGoplsVersion)
	lookupRaw := string(lookupBytes)
	wantPrefix := "golang.org/x/tools/gopls " + pinnedGoplsVersion + " h1:"
	var sumdbLine string
	for _, line := range strings.Split(lookupRaw, "\n") {
		if strings.HasPrefix(line, wantPrefix) {
			sumdbLine = line
			break
		}
	}
	if sumdbLine == "" || !strings.Contains(goplsManifestGoSum, sumdbLine+"\n") {
		t.Fatalf("gopls %s sumdb lookup entry %q is not pinned in go.sum", pinnedGoplsVersion, sumdbLine)
	}
	modFile, err := os.ReadFile(filepath.Join("manifests", "gopls", "go.mod"))
	if err != nil || string(modFile) != goplsManifestGoMod || !strings.Contains(string(modFile), "golang.org/x/tools/gopls "+pinnedGoplsVersion) {
		t.Fatalf("gopls manifest go.mod differs from generated embed mirror: %v", err)
	}
	sumFile, err := os.ReadFile(filepath.Join("manifests", "gopls", "go.sum"))
	if err != nil || string(sumFile) != goplsManifestGoSum {
		t.Fatalf("gopls manifest go.sum differs from generated embed mirror: %v", err)
	}
	// Confirm the reviewed Go module requires a supported compiler.
	if !strings.Contains(goplsManifestGoMod, "go 1.27.0") {
		t.Fatalf("gopls go.mod no longer declares reviewed go 1.27.0 minimum")
	}

	// 4. Locked TypeScript LSP and video npm manifests: exact pins and integrity for every package.
	checkNpmLock := func(dir string, expected map[string]string) {
		var pkg struct {
			Dependencies map[string]string `json:"dependencies"`
		}
		readJSONFile(t, filepath.Join("manifests", dir, "package.json"), &pkg)
		for name, version := range expected {
			if pkg.Dependencies[name] != version {
				t.Fatalf("%s package.json %s=%q, want %q", dir, name, pkg.Dependencies[name], version)
			}
		}
		var lock struct {
			LockfileVersion int    `json:"lockfileVersion"`
			Name            string `json:"name"`
			Packages        map[string]struct {
				Version      string            `json:"version"`
				Resolved     string            `json:"resolved"`
				Integrity    string            `json:"integrity"`
				Dependencies map[string]string `json:"dependencies"`
				Link         bool              `json:"link"`
			} `json:"packages"`
		}
		readJSONFile(t, filepath.Join("manifests", dir, "package-lock.json"), &lock)
		if lock.LockfileVersion < 3 || len(lock.Packages) == 0 {
			t.Fatalf("%s lockfile missing v3 package integrity graph", dir)
		}
		root := lock.Packages[""]
		for name, version := range expected {
			if root.Dependencies[name] != version {
				t.Fatalf("%s lock root %s=%q, want %q", dir, name, root.Dependencies[name], version)
			}
		}
		for key, entry := range lock.Packages {
			if key == "" || entry.Link {
				continue
			}
			if strings.TrimSpace(entry.Integrity) == "" || !strings.Contains(entry.Integrity, "sha512-") {
				t.Fatalf("%s lock package %s lacks integrity", dir, key)
			}
			if !strings.HasPrefix(entry.Resolved, "https://registry.npmjs.org/") {
				t.Fatalf("%s lock package %s resolved from unexpected registry %q", dir, key, entry.Resolved)
			}
		}
	}
	checkNpmLock("ts-lsp", map[string]string{"typescript-language-server": pinnedTSLSPVersion, "typescript": pinnedTSVersion})
	checkNpmLock("video", map[string]string{
		"remotion": pinnedVideoVersion, "@remotion/renderer": pinnedVideoVersion,
		"@remotion/cli": pinnedVideoVersion, "playwright-core": pinnedPlaywrightVersion,
	})
	if !strings.Contains(string(tsLSPPackageLock), `"typescript": "`+pinnedTSVersion+`"`) || !strings.Contains(string(videoPackageLock), `"remotion": "`+pinnedVideoVersion+`"`) {
		t.Fatal("embedded npm lock mirrors do not include reviewed pins")
	}

	// 5. Chrome Headless Shell archived artifact: pinned length, GCS generation, MD5 metadata and full SHA-256.
	for key, pin := range chromeHeadlessShellPins {
		headReq, err := http.NewRequest(http.MethodHead, pin.URL, nil)
		if err != nil {
			t.Fatal(err)
		}
		headResp, err := client.Do(headReq)
		if err != nil {
			t.Fatalf("HEAD %s: %v", pin.URL, err)
		}
		_ = headResp.Body.Close()
		if headResp.StatusCode != http.StatusOK || headResp.ContentLength != pin.Size {
			t.Fatalf("Chrome %s length mismatch: status=%d size=%d pin=%d", key, headResp.StatusCode, headResp.ContentLength, pin.Size)
		}
		if got := headResp.Header.Get("X-Goog-Generation"); got != pin.Generation {
			t.Fatalf("Chrome %s generation %q, pin %q", key, got, pin.Generation)
		}
		hashes := strings.Join(headResp.Header.Values("X-Goog-Hash"), ",")
		if !strings.Contains(hashes, "md5="+pin.MD5) {
			t.Fatalf("Chrome %s stored hash %q does not include pinned md5 %s", key, hashes, pin.MD5)
		}
		_, archive := provenanceGet(t, client, http.MethodGet, pin.URL)
		if int64(len(archive)) != pin.Size {
			t.Fatalf("Chrome %s downloaded size %d != pin %d", key, len(archive), pin.Size)
		}
		sha := sha256.Sum256(archive)
		if hex.EncodeToString(sha[:]) != strings.ToLower(pin.SHA256) {
			t.Fatalf("Chrome %s SHA-256 mismatch: got %x want %s", key, sha, pin.SHA256)
		}
		md5Sum := md5.Sum(archive)
		if base64.StdEncoding.EncodeToString(md5Sum[:]) != pin.MD5 {
			t.Fatalf("Chrome %s MD5 mismatch: got %s want %s", key, base64.StdEncoding.EncodeToString(md5Sum[:]), pin.MD5)
		}
	}
}
