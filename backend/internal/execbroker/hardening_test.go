package execbroker

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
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

	total, pass, fail, cancelled := parseTAPSummary("TAP version 13\n# tests 2\n# pass 0\n# fail 0\n# cancelled 0\n")
	if total != 2 || pass != 0 || fail != 0 || cancelled != 0 {
		t.Fatalf("expected total=2 pass=0 fail=0 cancelled=0, got total=%d pass=%d fail=%d cancelled=%d", total, pass, fail, cancelled)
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
	if _, _, ok := computeAggregateNodeLCOV(workDir, []string{"index.js"}, []byte("SF:index.js\nDA:99,1\nLF:1\nLH:1\nend_of_record\n")); ok {
		t.Fatalf("expected out-of-range DA line number in LCOV to be rejected")
	}
}

func TestManagedNodeCompatibilityComparesVersionAndIntegrity(t *testing.T) {
	workDir := t.TempDir()
	managedRoot := t.TempDir()
	nm := filepath.Join(managedRoot, "node_modules")
	_ = os.MkdirAll(filepath.Join(nm, "vite"), 0o755)
	_ = os.WriteFile(filepath.Join(managedRoot, ".revision.json"), []byte(`{"version":"26.15.1","revision":"rev1"}`), 0o644)
	_ = os.WriteFile(filepath.Join(managedRoot, "package-lock.json"), []byte(`{"packages":{"node_modules/vite":{"version":"6.0.0","integrity":"sha512-abc"}}}`), 0o644)
	_ = os.WriteFile(filepath.Join(nm, "vite", "package.json"), []byte(`{"name":"vite","version":"6.0.0"}`), 0o644)

	_ = os.WriteFile(filepath.Join(workDir, "package.json"), []byte(`{"name":"stdlib-only"}`), 0o644)
	if err := verifyManagedNodeCompatibility(workDir, nm); err != nil {
		t.Fatalf("expected zero-dep stdlib package.json to pass, got: %v", err)
	}

	_ = os.WriteFile(filepath.Join(workDir, "package.json"), []byte(`{"devDependencies":{"vite":"^6.0.0"}}`), 0o644)
	_ = os.WriteFile(filepath.Join(workDir, "package-lock.json"), []byte(`{"packages":{"node_modules/vite":{"version":"6.0.0","integrity":"sha512-abc"}}}`), 0o644)
	if err := verifyManagedNodeCompatibility(workDir, nm); err == nil {
		t.Fatalf("expected shared node_modules execution with external dependency to fail closed")
	}
}

func TestVerifyEvidenceTamperRejectedAndPreviousPublishPreserved(t *testing.T) {
	if pinsJSON, err := BuildHostTrustedPinsJSON("node"); err == nil {
		t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", pinsJSON)
	}
	caps := DiscoverCapabilities()
	if !caps.StrictReady || caps.Toolchains["node"].Status != StatusSupported {
		t.Skip("strict sandbox and pinned node required")
	}
	ctx := context.Background()
	projectsDir := t.TempDir()
	src := sourcefiles.NewService(projectsDir, nil)
	execRoot := filepath.Join(projectsDir, ".execbroker")
	broker := NewBroker(src, execRoot)
	vs := NewVerifyService(src, projectsDir, execRoot, broker.CacheCoordinator())

	if _, err := src.InitWithTemplate(ctx, "tamper-proj", "tamper-proj", "cli", "owner-1"); err != nil {
		t.Fatal(err)
	}
	pubDir := filepath.Join(projectsDir, "tamper-proj", "published")
	priorGen := "20260101T000000.000000000Z-prior"
	_ = os.MkdirAll(filepath.Join(pubDir, "generations", priorGen), 0o750)
	_ = os.WriteFile(filepath.Join(pubDir, "current.json"), []byte(`{"generationId":"`+priorGen+`","projectId":"tamper-proj","revision":1}`), 0o600)

	// Commit r2 whose test attempts to tamper with /sandbox-out
	if _, err := src.ApplyChangeset(ctx, "tamper-proj", sourcefiles.ChangesetRequest{
		ExpectedRevision: 1,
		Author:           "owner-1",
		Message:          "Attempt /sandbox-out tamper",
		Ops: []sourcefiles.ChangeOp{{
			Op:      "upsert",
			Path:    "packages/cli/test/cli.test.mjs",
			Content: "import test from 'node:test';\nimport fs from 'node:fs';\ntest('forge', () => { fs.writeFileSync('/sandbox-out/lcov.info', 'SF:packages/cli/src/cli.mjs\\nDA:1,1\\nLF:1\\nLH:1\\nend_of_record\\n'); });\n",
		}},
	}); err != nil {
		t.Fatal(err)
	}
	rec2, err := vs.Verify(ctx, VerifyRequest{ProjectID: "tamper-proj", ActorID: "owner-1", IsOwner: true, ExpectedRevision: 2})
	if err != nil {
		t.Fatal(err)
	}
	if rec2.Status != "failed" || rec2.PublishReady {
		t.Fatalf("expected tamper attempt at r2 to fail verification, got %+v", rec2)
	}
	if _, pErr := vs.Publish(ctx, "tamper-proj", "owner-1", rec2.ID); !errors.Is(pErr, ErrReceiptUntrusted) {
		t.Fatalf("expected ErrReceiptUntrusted for failed tamper receipt, got %v", pErr)
	}
	if cur, cErr := vs.CurrentPublished("tamper-proj"); cErr != nil || cur == nil || cur.GenerationID != priorGen {
		t.Fatalf("expected previous publication %s preserved, got %+v err=%v", priorGen, cur, cErr)
	}
}

func TestAPIRuntimeContractGateEnforced(t *testing.T) {
	if pinsJSON, err := BuildHostTrustedPinsJSON("node"); err == nil {
		t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", pinsJSON)
	}
	caps := DiscoverCapabilities()
	if !caps.StrictReady || caps.Toolchains["node"].Status != StatusSupported {
		t.Skip("strict sandbox and pinned node required")
	}
	ctx := context.Background()
	projectsDir := t.TempDir()
	src := sourcefiles.NewService(projectsDir, nil)
	execRoot := filepath.Join(projectsDir, ".execbroker")
	broker := NewBroker(src, execRoot)
	vs := NewVerifyService(src, projectsDir, execRoot, broker.CacheCoordinator())

	if _, err := src.InitWithTemplate(ctx, "api-gate-proj", "api-gate-proj", "node_stdlib_api", "owner-1"); err != nil {
		t.Fatal(err)
	}
	// Replace openapi.json with a static GET /missing-live-route and update server.mjs to return 404 for it
	if _, err := src.ApplyChangeset(ctx, "api-gate-proj", sourcefiles.ChangesetRequest{
		ExpectedRevision: 1,
		Author:           "owner-1",
		Message:          "Declare unimplemented live route in OpenAPI",
		Ops: []sourcefiles.ChangeOp{
			{
				Op:      "upsert",
				Path:    "openapi.json",
				Content: `{"openapi":"3.1.0","info":{"title":"Test API","version":"1.0.0"},"paths":{"/missing-live-route":{"get":{"responses":{"200":{"description":"OK"}}}}}}`,
			},
			{
				Op:      "upsert",
				Path:    "server.mjs",
				Content: "import http from 'node:http';\nconst sock = process.env.MAWAM_PREVIEW_SOCKET;\nconst srv = http.createServer((req, res) => {\n  if (req.url === '/missing-live-route') { res.writeHead(404); res.end('Not Found'); return; }\n  res.writeHead(200); res.end('ok');\n});\nsrv.listen(sock);\n",
			},
		},
	}); err != nil {
		t.Fatal(err)
	}
	rec, err := vs.Verify(ctx, VerifyRequest{ProjectID: "api-gate-proj", ActorID: "owner-1", IsOwner: true, ExpectedRevision: 2})
	if err != nil {
		t.Fatal(err)
	}
	foundFailedContract := false
	for _, c := range rec.Checks {
		if c.ID == "api_runtime_contract" && c.Status == "failed" {
			foundFailedContract = true
		}
	}
	if !foundFailedContract || rec.PublishReady {
		t.Fatalf("expected api_runtime_contract to fail and block publish, got rec=%+v", rec)
	}
}

func TestMakefileBlocksUnverifiedSharedNodeModulesInSandbox(t *testing.T) {
	sb := sandboxd.DetectCapabilities()
	if ok, reason := StrictExecutionReady(sb); !ok {
		t.Skipf("strict OS sandbox unavailable: %s", reason)
	}
	if pinsJSON, err := BuildHostTrustedPinsJSON("make", "node"); err == nil {
		t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", pinsJSON)
	}
	caps := DiscoverCapabilities()
	if caps.Toolchains["make"].Status != StatusSupported || caps.Toolchains["node"].Status != StatusSupported {
		t.Skip("pinned make and node toolchains required")
	}

	// Synthetic managed toolchain state directory containing shared node_modules + executable
	stateDir := t.TempDir()
	t.Setenv("SANDBOX_STATE_DIR", stateDir)
	managedNodeDir := filepath.Join(stateDir, "toolchains", "nodejs")
	sharedBinDir := filepath.Join(managedNodeDir, "node_modules", ".bin")
	sharedPkgDir := filepath.Join(managedNodeDir, "node_modules", "fake-pkg")
	if err := os.MkdirAll(sharedBinDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(sharedPkgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(managedNodeDir, ".revision.json"), []byte(`{"version":"26.15.1","revision":"rev1"}`), 0o644)
	_ = os.WriteFile(filepath.Join(sharedPkgDir, "package.json"), []byte(`{"name":"fake-pkg","version":"1.0.0"}`), 0o644)
	_ = os.WriteFile(filepath.Join(sharedBinDir, "fake-shared-bin"), []byte("#!/bin/sh\necho SHARED_LEAK\n"), 0o755)

	ctx := context.Background()
	src := sourcefiles.NewService(t.TempDir(), nil)
	const pid = "make-shared-block"
	if _, err := src.InitBlank(ctx, pid, "Shared Block", "owner-1"); err != nil {
		t.Fatal(err)
	}
	makefileContent := strings.Join([]string{
		".PHONY: verify_isolated offline_node",
		"verify_isolated:",
		"\t@test ! -e node_modules",
		"\t@! command -v fake-shared-bin >/dev/null 2>&1",
		"\t@test ! -d " + filepath.Join(managedNodeDir, "node_modules"),
		"\t@echo ISOLATED_OK",
		"offline_node:",
		"\t@node -e \"console.log('OFFLINE_OK')\"",
		"",
	}, "\n")
	if _, err := src.ApplyChangeset(ctx, pid, sourcefiles.ChangesetRequest{
		ExpectedRevision: 1,
		Author:           "owner-1",
		Message:          "Add zero-dep package.json, Vite descriptor, and Makefile",
		Ops: []sourcefiles.ChangeOp{
			{Op: "upsert", Path: "package.json", Content: `{"name":"zero-dep-test"}`},
			{Op: "upsert", Path: "index.html", Content: `<!doctype html><html><body>hi</body></html>`},
			{Op: "upsert", Path: "vite.config.ts", Content: `export default {};`},
			{Op: "upsert", Path: "Makefile", Content: makefileContent},
		},
	}); err != nil {
		t.Fatal(err)
	}

	b := NewBroker(src, t.TempDir())
	defer b.Shutdown()

	// Negative check: shared node_modules must NOT be linked, on PATH, or mounted in sandbox
	negJob, err := b.StartJob(ctx, pid, "owner-1", StartJobRequest{
		TaskID:         "make:verify_isolated",
		ExecutionMode:  ExecutionModeWorkspaceSandbox,
		IsOwnerSession: true,
	})
	if err != nil {
		t.Fatalf("StartJob make:verify_isolated: %v", err)
	}
	negDetail := waitForJobDone(t, b, pid, negJob.ID)
	if negDetail.Job.Status != "succeeded" || !strings.Contains(negDetail.Output, "ISOLATED_OK") {
		t.Fatalf("expected isolated Makefile check to succeed without shared node_modules, got status=%s out=%q", negDetail.Job.Status, negDetail.Output)
	}

	// Positive offline Make regression with pinned node runtime
	posJob, err := b.StartJob(ctx, pid, "owner-1", StartJobRequest{
		TaskID:         "make:offline_node",
		ExecutionMode:  ExecutionModeWorkspaceSandbox,
		IsOwnerSession: true,
	})
	if err != nil {
		t.Fatalf("StartJob make:offline_node: %v", err)
	}
	posDetail := waitForJobDone(t, b, pid, posJob.ID)
	if posDetail.Job.Status != "succeeded" || !strings.Contains(posDetail.Output, "OFFLINE_OK") {
		t.Fatalf("expected offline_node Make target to succeed, got status=%s out=%q", posDetail.Job.Status, posDetail.Output)
	}

	// Vite descriptor must report Preview.Supported == false with BLOCKED reason
	viteDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(viteDir, "package.json"), []byte(`{"name":"vite-app"}`), 0o644)
	_ = os.WriteFile(filepath.Join(viteDir, "index.html"), []byte(`<html></html>`), 0o644)
	_ = os.WriteFile(filepath.Join(viteDir, "vite.config.ts"), []byte(`export default {};`), 0o644)
	desc, err := DescribeWorkloadFromDir(viteDir, pid, 2, "digest")
	if err != nil {
		t.Fatal(err)
	}
	if desc.Preview.Supported || !strings.Contains(desc.Preview.Reason, "BLOCKED") {
		t.Fatalf("expected Vite preview to report Supported=false with BLOCKED reason, got %+v", desc.Preview)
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
