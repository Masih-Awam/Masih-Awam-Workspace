package sandboxd

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestReviewedManifestPinsAndTargets(t *testing.T) {
	if nodeJSVersion != "26.15.1" {
		t.Fatalf("unexpected Node.js target %q", nodeJSVersion)
	}
	for _, key := range []string{"linux/amd64/tar.xz", "darwin/amd64/tar.gz", "windows/amd64/zip"} {
		pin, err := nodeArchivePin(strings.Split(key, "/")[0], strings.Split(key, "/")[1], strings.Split(key, "/")[2])
		if err != nil {
			t.Fatalf("node pin %s: %v", key, err)
		}
		if len(pin.SHA256) != 64 || !validSHA256Hex(pin.SHA256) || !strings.HasPrefix(pin.URL, "https://nodejs.org/dist/v26.15.1/") {
			t.Fatalf("invalid node pin %s: %+v", key, pin)
		}
	}
	if pin, err := nodeArchivePin("windows", "amd64", "zip"); err != nil || len(pin.SHA256) != 64 || !validSHA256Hex(pin.SHA256) || pin.Platform != "win-x64" {
		t.Fatalf("Windows Node.js pin invalid: %+v %v", pin, err)
	}
	if _, err := nodeArchivePin("windows", "arm64", "zip"); !errors.Is(err, ErrTrustPinMissing) {
		t.Fatalf("expected missing Windows arm64 pin, got %v", err)
	}
	if rustAnalyzerReleaseTag != "2026-12-21" || rustAnalyzerVersion != "0.3.3162" {
		t.Fatalf("unexpected rust target %s/%s", rustAnalyzerReleaseTag, rustAnalyzerVersion)
	}
	for _, arch := range [][2]string{{"linux", "amd64"}, {"darwin", "amd64"}, {"windows", "amd64"}} {
		asset, err := rustAnalyzerAsset(arch[0], arch[1])
		if err != nil {
			t.Fatalf("rust asset %v: %v", arch, err)
		}
		if len(asset.SHA256) != 64 || !validSHA256Hex(asset.SHA256) {
			t.Fatalf("rust asset missing reviewed digest: %+v", asset)
		}
	}
	if pin, err := chromeHeadlessShellPin("linux", "amd64"); err != nil || len(pin.SHA256) != 64 || pin.MD5 == "" || pin.Generation == "" || pin.Size <= 0 {
		t.Fatalf("chrome pin linux/amd64: %+v %v", pin, err)
	}
	if pin, err := chromeHeadlessShellPin("darwin", "amd64"); err != nil || len(pin.SHA256) != 64 || pin.MD5 == "" || pin.Generation == "" || pin.Size <= 0 {
		t.Fatalf("chrome pin darwin/amd64: %+v %v", pin, err)
	}
	if pin, err := chromeHeadlessShellPin("windows", "amd64"); err != nil || len(pin.SHA256) != 64 || pin.MD5 == "" || pin.Generation == "" || pin.Size <= 0 {
		t.Fatalf("chrome pin windows/amd64: %+v %v", pin, err)
	}
	if _, err := videoCompositorPackage("windows", "amd64"); err != nil {
		t.Fatalf("Windows Remotion compositor missing: %v", err)
	}
	if _, err := chromeHeadlessShellPin("linux", "arm64"); !errors.Is(err, ErrTrustPinMissing) {
		t.Fatalf("expected arm64 video pin to fail closed, got %v", err)
	}
	if goplsManifestGoMod == "" || !strings.Contains(goplsManifestGoMod, "golang.org/x/tools/gopls v0.25.0") {
		t.Fatal("gopls reviewed go.mod missing exact v0.25.0 require")
	}
	if !strings.Contains(goplsManifestGoSum, "golang.org/x/tools/gopls v0.25.0") {
		t.Fatal("gopls reviewed go.sum missing exact module checksum")
	}
	if !strings.Contains(string(tsLSPPackageLock), `"typescript": "5.8.3"`) || !strings.Contains(string(tsLSPPackageLock), `"typescript-language-server": "4.3.3"`) {
		t.Fatal("ts-lsp lock manifest missing exact reviewed pins")
	}
	if strings.Contains(string(videoPackageJSON), `"^`) || !strings.Contains(string(videoPackageJSON), `"remotion": "4.0.551"`) {
		t.Fatal("video manifest must pin exact Remotion packages without floating ranges")
	}
}

func TestLSPVersionNormalizationAndProbes(t *testing.T) {
	if got, ok := parseRustAnalyzerVersion("rust-analyzer 0.3.3162-standalone\n"); !ok || got != "0.3.3162" {
		t.Fatalf("rust version normalization = %q (%v), want 0.3.3162", got, ok)
	}
	if got, ok := parseRustAnalyzerVersion("rust-analyzer 2025-04-28-standalone\n"); ok {
		t.Fatalf("historical date tag must not masquerade as a semantic version: %q", got)
	}
	if got := parseVersionFromText("typescript-language-server 4.3.3"); got != "4.3.3" {
		t.Fatalf("ts version parse = %q", got)
	}
	if got, ok := parseSemverFromOutput(`gopls\s+(v\d+\.\d+\.\d+)`, "golang.org/x/tools/gopls v0.25.0"); !ok || got != "v0.25.0" {
		t.Fatalf("gopls version parse = %q %v", got, ok)
	}
	if cmp, ok := compareNumericSemver("26.15.1", "26.15.1"); !ok || cmp != 0 {
		t.Fatalf("semver equality failed: %d %v", cmp, ok)
	}
	if cmp, ok := compareNumericSemver("0.3.3162", "2025-04-28"); ok {
		t.Fatalf("date must not be lexically/semantically compared as version: %d", cmp)
	}
}

func TestMissingPrerequisitesAreExplicitAndNoHostFallback(t *testing.T) {
	ts := mustTestToolchains(t, t.TempDir())
	t.Setenv("PATH", t.TempDir())
	t.Setenv("MAWAM_GO_BIN", filepath.Join(t.TempDir(), "missing", "bin", "go"))
	t.Setenv("GOROOT", "")
	if err := ts.installGoplsLSP(context.Background()); !errors.Is(err, ErrMissingPrerequisite) {
		t.Fatalf("go-lsp without Go compiler: got %v, want ErrMissingPrerequisite", err)
	}
	if err := ts.installRustAnalyzerLSP(context.Background()); !errors.Is(err, ErrMissingPrerequisite) {
		t.Fatalf("rust-lsp without rustc/cargo: got %v, want ErrMissingPrerequisite", err)
	}
}

func TestSanitizedLSPEnvExcludesHostSecrets(t *testing.T) {
	t.Setenv("AWS_SECRET_ACCESS_KEY", "super-secret")
	env := sanitizedLSPEnv("/tmp/lsp-work", "/usr/bin:/bin", "GOPROXY=https://proxy.golang.org,direct")
	joined := strings.Join(env, "\n")
	if strings.Contains(joined, "AWS_SECRET_ACCESS_KEY") || strings.Contains(joined, "super-secret") {
		t.Fatalf("sanitizedLSPEnv leaked host secret: %s", joined)
	}
	if !strings.Contains(joined, "LANG=C.UTF-8") || !strings.Contains(joined, "GOPROXY=https://proxy.golang.org,direct") {
		t.Fatalf("sanitizedLSPEnv missing required entries: %s", joined)
	}
}
