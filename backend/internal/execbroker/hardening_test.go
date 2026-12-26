package execbroker

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

func TestInlineLocalAssetsRejectsSymlinksAndEscape(t *testing.T) {
	workDir := t.TempDir()
	distDir := filepath.Join(workDir, "dist")
	if err := os.MkdirAll(distDir, 0o755); err != nil {
		t.Fatal(err)
	}
	secretFile := filepath.Join(workDir, "secret.js")
	if err := os.WriteFile(secretFile, []byte("console.log('SECRET')"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secretFile, filepath.Join(distDir, "evil.js")); err != nil {
		t.Skip("symlinks unsupported in temp dir")
	}
	indexHTML := `<!doctype html><html><head></head><body><script type="module" src="./evil.js"></script></body></html>`
	if err := os.WriteFile(filepath.Join(distDir, "index.html"), []byte(indexHTML), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := inlineLocalAssetsIntoHTML(workDir, distDir); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	out, err := os.ReadFile(filepath.Join(distDir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "SECRET") {
		t.Fatalf("symlinked asset must not be inlined into HTML: %s", string(out))
	}

	// Symlinked index.html must fail closed.
	_ = os.Remove(filepath.Join(distDir, "index.html"))
	_ = os.Symlink(secretFile, filepath.Join(distDir, "index.html"))
	if err := inlineLocalAssetsIntoHTML(workDir, distDir); err == nil {
		t.Fatalf("expected symlinked index.html to be rejected")
	}
}

func TestValidateGoCoverageTAPAndLCOVHardening(t *testing.T) {
	if validateGoCoverageProfile([]string{"main.go"}, []byte("mode: set\nexample.com/app/main.go:1.1,2.2 1 1\n")) {
		t.Fatalf("expected non-atomic coverage mode to be rejected")
	}
	if validateGoCoverageProfile([]string{"main.go", "other.go"}, []byte("mode: atomic\nexample.com/app/main.go:1.1,2.2 1 1\n")) {
		t.Fatalf("expected incomplete Go file inventory in coverage profile to be rejected")
	}
	if validateGoCoverageProfile([]string{"main.go"}, []byte("mode: atomic\nunknown.go:1.1,2.2 1 1\n")) {
		t.Fatalf("expected unknown Go file in coverage profile to be rejected")
	}
	if validateGoCoverageProfile([]string{"main.go"}, []byte("mode: atomic\nmain.go:1.1,2.2 1 1\nmain.go:1.1,2.2 1 1\n")) {
		t.Fatalf("expected duplicate block in Go coverage profile to be rejected")
	}
	if !validateGoCoverageProfile([]string{"main.go", "main_test.go"}, []byte("mode: atomic\nexample.com/app/main.go:1.1,2.2 1 1\n")) {
		t.Fatalf("expected valid atomic Go coverage profile to pass")
	}

	pass, fail := parseTAPSummary("TAP version 13\n# tests 2\n# pass 0\n# fail 0\n")
	if pass != 0 || fail != 0 {
		t.Fatalf("expected pass=0 fail=0, got pass=%d fail=%d", pass, fail)
	}

	workDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(workDir, "index.js"), []byte("export const a = 1;\n"), 0o644)
	if _, _, ok := computeAggregateNodeLCOV(workDir, []string{"index.js"}, []byte("SF:index.js\nLF:1\nLH:2\nend_of_record\n")); ok {
		t.Fatalf("expected LH > LF in LCOV to be rejected")
	}
	if _, _, ok := computeAggregateNodeLCOV(workDir, []string{"index.js"}, []byte("SF:index.js\nLF:1\nLH:1\nend_of_record\n")); ok {
		t.Fatalf("expected LCOV without matching DA records to be rejected")
	}
	if _, _, ok := computeAggregateNodeLCOV(workDir, []string{"index.js"}, []byte("SF:index.js\nDA:1,1\nLF:1\nLH:1\nSF:index.js\nDA:1,1\nLF:1\nLH:1\nend_of_record\n")); ok {
		t.Fatalf("expected duplicate SF in LCOV to be rejected")
	}
	if _, _, ok := computeAggregateNodeLCOV(workDir, []string{"index.js"}, []byte("SF:../../etc/passwd\nDA:1,1\nLF:1\nLH:1\nend_of_record\n")); ok {
		t.Fatalf("expected escaping SF path in LCOV to be rejected")
	}
	if cov, lf, ok := computeAggregateNodeLCOV(workDir, []string{"index.js"}, []byte("SF:index.js\nDA:1,1\nLF:1\nLH:1\nend_of_record\n")); !ok || lf != 1 || cov != 100 {
		t.Fatalf("expected valid LCOV with matching DA/LF/LH to pass, got ok=%v lf=%d cov=%v", ok, lf, cov)
	}
}

func TestPublishSharesAuthoritativeSourceLockAcrossServices(t *testing.T) {
	projectsDir := t.TempDir()
	svcA := sourcefiles.NewService(projectsDir, nil)
	svcB := sourcefiles.NewService(projectsDir, nil)
	ctx := context.Background()
	const pid = "lock-test-proj"
	if _, err := svcA.InitBlank(ctx, pid, "Lock Test", "owner"); err != nil {
		t.Fatal(err)
	}

	entered := make(chan struct{})
	release := make(chan struct{})
	lockDone := make(chan error, 1)
	go func() {
		lockDone <- svcA.WithProjectWriteLock(ctx, pid, func(rev int64, _ string) error {
			close(entered)
			<-release
			return nil
		})
	}()
	<-entered

	applyDone := make(chan error, 1)
	go func() {
		_, err := svcB.ApplyChangeset(ctx, pid, sourcefiles.ChangesetRequest{
			ExpectedRevision: 1,
			Message:          "concurrent edit",
			Ops:              []sourcefiles.ChangeOp{{Op: "upsert", Path: "a.txt", Content: "hi\n"}},
		})
		applyDone <- err
	}()

	select {
	case err := <-applyDone:
		t.Fatalf("expected ApplyChangeset on independent Service to block under authoritative .lock, but finished early: %v", err)
	case <-time.After(150 * time.Millisecond):
	}

	close(release)
	if err := <-lockDone; err != nil {
		t.Fatal(err)
	}
	if err := <-applyDone; err != nil {
		t.Fatalf("expected ApplyChangeset to succeed after lock release: %v", err)
	}
}
