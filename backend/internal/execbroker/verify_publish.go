package execbroker

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

const (
	ProvenanceTrustedVerified  = "TRUSTED_VERIFIED"
	DefaultCoverageThreshold   = 90.0
	maxVerifyOutputBytes       = 128 * 1024
	maxStoredReceiptsPerProj   = 30
)

var (
	ErrReceiptNotFound  = errors.New("verification receipt not found")
	ErrReceiptUntrusted = errors.New("verification receipt is untrusted or not publish-ready")
	ErrReceiptStale     = errors.New("verification receipt is stale for current source revision")
)

// VerificationCheck records the server-evaluated result of one verification gate.
type VerificationCheck struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Status   string `json:"status"` // "passed" | "failed" | "blocked" | "not_applicable"
	Required bool   `json:"required"`
	Detail   string `json:"detail,omitempty"`
}

// SourceVerificationReceipt is a revision-bound, server-evaluated verification receipt.
type SourceVerificationReceipt struct {
	SchemaVersion      int                 `json:"schemaVersion"`
	ID                 string              `json:"id"`
	ProjectID          string              `json:"projectId"`
	Revision           int64               `json:"revision"`
	TreeDigest         string              `json:"treeDigest"`
	ManifestDigest     string              `json:"manifestDigest"`
	ToolchainDigests   map[string]string   `json:"toolchainDigests,omitempty"`
	WorkloadKind       string              `json:"workloadKind"`
	Profile            string              `json:"profile"`
	Provenance         string              `json:"provenance"`
	Status             string              `json:"status"` // "passed" | "failed" | "blocked" | "stale"
	PublishReady       bool                `json:"publishReady"`
	CoveragePercent    *float64            `json:"coveragePercent,omitempty"`
	CoverageApplicable bool                `json:"coverageApplicable"`
	CoverageThreshold  float64             `json:"coverageThreshold"`
	Checks             []VerificationCheck `json:"checks"`
	IssuedBy           string              `json:"issuedBy"`
	IssuedAt           time.Time           `json:"issuedAt"`
}

// PublishedSourceArtifact records the atomically promoted immutable High-Code artifact.
type PublishedSourceArtifact struct {
	GenerationID   string    `json:"generationId"`
	ProjectID      string    `json:"projectId"`
	Revision       int64     `json:"revision"`
	TreeDigest     string    `json:"treeDigest"`
	ArtifactDigest string    `json:"artifactDigest"`
	ReceiptID      string    `json:"receiptId"`
	Provenance     string    `json:"provenance"`
	PublishedBy    string    `json:"publishedBy"`
	PublishedAt    time.Time `json:"publishedAt"`
	FileCount      int       `json:"fileCount"`
}

// VerifyService executes trusted source-first verification, issues receipts, and promotes verified artifacts atomically.
type VerifyService struct {
	src         *sourcefiles.Service
	projectsDir string
	execRoot    string
	caches      *CacheCoordinator
	mu          sync.Mutex
}

// NewVerifyService constructs a VerifyService rooted at projectsDir and execRoot.
func NewVerifyService(src *sourcefiles.Service, projectsDir, execRoot string, caches *CacheCoordinator) *VerifyService {
	if caches == nil {
		caches = NewCacheCoordinator(execRoot)
	}
	return &VerifyService{src: src, projectsDir: projectsDir, execRoot: execRoot, caches: caches}
}

var (
	goCovRe   = regexp.MustCompile(`coverage:\s+([0-9]+(?:\.[0-9]+)?)%`)
	nodeCovRe = regexp.MustCompile(`all files\s*\|\s*([0-9]+(?:\.[0-9]+)?)`)
)

// Verify checks out the committed source revision, runs trusted sandboxed gates, and persists a receipt.
func (s *VerifyService) Verify(ctx context.Context, projectID, actorID string, expectedRev int64, expectedDigest string) (SourceVerificationReceipt, error) {
	if s.src == nil {
		return SourceVerificationReceipt{}, errors.New("source service is not configured")
	}
	runID := "ver-" + uuid.NewString()[:12]
	workDir := filepath.Join(s.execRoot, "verify-work", projectID, runID)
	if err := os.MkdirAll(workDir, 0o750); err != nil {
		return SourceVerificationReceipt{}, err
	}
	defer func() { _ = os.RemoveAll(workDir) }()

	rev, digest, err := checkoutToWorkDir(ctx, s.src, projectID, workDir)
	if err != nil {
		return SourceVerificationReceipt{}, err
	}
	if (expectedRev > 0 && expectedRev != rev) || (expectedDigest != "" && expectedDigest != digest) {
		return SourceVerificationReceipt{
			SchemaVersion: 2, ID: runID, ProjectID: projectID, Revision: rev, TreeDigest: digest,
			Provenance: ProvenanceTrustedVerified, Status: "stale", PublishReady: false,
			CoverageThreshold: DefaultCoverageThreshold, IssuedBy: actorID, IssuedAt: time.Now().UTC(),
		}, nil
	}

	desc, err := DescribeWorkloadFromDir(workDir, projectID, rev, digest)
	if err != nil {
		return SourceVerificationReceipt{}, err
	}
	caps := DiscoverCapabilities()
	manDigest := computeManifestDigest(workDir)
	tcDigests := map[string]string{}
	for k, p := range caps.Toolchains {
		if p.BinarySHA256 != "" {
			tcDigests[k] = p.BinarySHA256
		}
	}

	rec := SourceVerificationReceipt{
		SchemaVersion: 2, ID: runID, ProjectID: projectID, Revision: rev, TreeDigest: digest,
		ManifestDigest: manDigest, ToolchainDigests: tcDigests, WorkloadKind: desc.WorkloadKind,
		Profile: desc.Profile, Provenance: ProvenanceTrustedVerified,
		CoverageThreshold: DefaultCoverageThreshold, IssuedBy: actorID, IssuedAt: time.Now().UTC(),
	}

	// 1. Strict sandbox isolation check
	strictOK, strictReason := StrictExecutionReady(caps.Sandbox)
	rec.Checks = append(rec.Checks, checkBool("sandbox_isolation", "Strict OS Sandbox Isolation", true, strictOK, strictReason, "passed", "blocked"))

	// 2. Dependencies readiness
	depsBlocked := false
	if reason, blocked := desc.BlockedCapabilities["preview"]; blocked && strings.Contains(reason, "dependencies are not installed") {
		depsBlocked = true
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "dependencies_ready", Name: "Pinned Dependencies Restored", Status: "blocked", Required: true, Detail: reason})
	}

	// 3. Static security & secret scan
	if secErr := checkWorkDirSecurity(workDir, desc.Language); secErr != nil {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "static_security", Name: "Static Security & Secret Scan", Status: "failed", Required: true, Detail: secErr.Error()})
	} else {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "static_security", Name: "Static Security & Secret Scan", Status: "passed", Required: true, Detail: "no secret files or policy violations"})
	}

	// 4. Language-specific tests & real coverage (>= 90% when applicable)
	if !depsBlocked {
		s.evaluateLanguageGates(ctx, &rec, caps, desc, workDir, strictOK)
	}

	// 5. OpenAPI 3.1.0 validation if applicable
	if desc.OpenAPIPath != "" && (desc.WorkloadKind == "api" || desc.WorkloadKind == "fullstack") {
		if _, _, oErr := InspectOpenAPI(ctx, s.src, projectID, rev); oErr != nil {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "openapi_spec", Name: "OpenAPI 3.1.0 Contract Spec", Status: "failed", Required: true, Detail: oErr.Error()})
		} else {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "openapi_spec", Name: "OpenAPI 3.1.0 Contract Spec", Status: "passed", Required: true, Detail: "OpenAPI 3.1.0 validated"})
		}
	}

	// 6. SQL workload gate (AGENTS.md §6 keeps live migration blocked)
	if desc.WorkloadKind == "sql" {
		sqlInfo, sErr := InspectSQLWorkspace(ctx, s.src, projectID)
		if sErr != nil {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "sql_static", Name: "SQL Migration Plan Hints", Status: "failed", Required: true, Detail: sErr.Error()})
		} else {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "sql_static", Name: "SQL Migration Plan Hints", Status: "passed", Required: true, Detail: fmt.Sprintf("%d migration file(s) hashed", len(sqlInfo.Migrations))})
		}
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "sql_engine_exec", Name: "Engine SQL Migration Verification", Status: "blocked", Required: true, Detail: "raw SQL migration execution is BLOCKED by AGENTS.md §6"})
	}

	hasFail, hasBlock := false, false
	for _, c := range rec.Checks {
		if !c.Required {
			continue
		}
		switch c.Status {
		case "failed":
			hasFail = true
		case "blocked":
			hasBlock = true
		}
	}
	switch {
	case hasFail:
		rec.Status = "failed"
	case hasBlock:
		rec.Status = "blocked"
	default:
		rec.Status = "passed"
		rec.PublishReady = true
	}

	if err := s.saveReceipt(projectID, rec); err != nil {
		return SourceVerificationReceipt{}, err
	}
	return rec, nil
}

func (s *VerifyService) evaluateLanguageGates(ctx context.Context, rec *SourceVerificationReceipt, caps CapabilityReport, desc WorkloadDescriptor, workDir string, strictOK bool) {
	switch desc.Language {
	case "go":
		rec.CoverageApplicable = true
		if !strictOK {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "tests_coverage", Name: "Go Tests & Coverage (>=90%)", Status: "blocked", Required: true, Detail: "strict sandbox unavailable"})
			return
		}
		probe, err := VerifyTrustedAdmission(caps, "go", false)
		if err != nil {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "tests_coverage", Name: "Go Tests & Coverage (>=90%)", Status: "blocked", Required: true, Detail: err.Error()})
			return
		}
		if vOut, vErr := runSandboxedVerifyCmd(ctx, probe, workDir, []string{"vet", "./..."}); vErr != nil {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "go_vet", Name: "Go Vet", Status: "failed", Required: true, Detail: sanitizeWorkDirText(vOut, workDir)})
		} else {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "go_vet", Name: "Go Vet", Status: "passed", Required: true})
		}
		out, tErr := runSandboxedVerifyCmd(ctx, probe, workDir, []string{"test", "-cover", "./..."})
		cov, hasCov := parseMaxCoverage(goCovRe, out)
		if hasCov {
			rec.CoveragePercent = &cov
		}
		if tErr != nil {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "tests_coverage", Name: "Go Tests & Coverage (>=90%)", Status: "failed", Required: true, Detail: sanitizeWorkDirText(out, workDir)})
		} else if !hasCov || cov < DefaultCoverageThreshold {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "tests_coverage", Name: "Go Tests & Coverage (>=90%)", Status: "failed", Required: true, Detail: fmt.Sprintf("measured coverage %.1f%% below %.0f%% threshold", cov, DefaultCoverageThreshold)})
		} else {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "tests_coverage", Name: "Go Tests & Coverage (>=90%)", Status: "passed", Required: true, Detail: fmt.Sprintf("%.1f%% statement coverage", cov)})
		}
	case "javascript":
		rec.CoverageApplicable = true
		if !strictOK {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "tests_coverage", Name: "Node.js Tests & Coverage (>=90%)", Status: "blocked", Required: true, Detail: "strict sandbox unavailable"})
			return
		}
		probe, err := VerifyTrustedAdmission(caps, "node", false)
		if err != nil {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "tests_coverage", Name: "Node.js Tests & Coverage (>=90%)", Status: "blocked", Required: true, Detail: err.Error()})
			return
		}
		out, tErr := runSandboxedVerifyCmd(ctx, probe, workDir, []string{"--test", "--experimental-test-coverage"})
		cov, hasCov := parseMaxCoverage(nodeCovRe, out)
		if hasCov {
			rec.CoveragePercent = &cov
		}
		if tErr != nil {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "tests_coverage", Name: "Node.js Tests & Coverage (>=90%)", Status: "failed", Required: true, Detail: sanitizeWorkDirText(out, workDir)})
		} else if !hasCov || cov < DefaultCoverageThreshold {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "tests_coverage", Name: "Node.js Tests & Coverage (>=90%)", Status: "failed", Required: true, Detail: fmt.Sprintf("measured line coverage %.1f%% below %.0f%% threshold", cov, DefaultCoverageThreshold)})
		} else {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "tests_coverage", Name: "Node.js Tests & Coverage (>=90%)", Status: "passed", Required: true, Detail: fmt.Sprintf("%.1f%% line coverage", cov)})
		}
	case "rust":
		rec.CoverageApplicable = true
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "tests_coverage", Name: "Rust Coverage", Status: "blocked", Required: true, Detail: "cargo-llvm-cov/tarpaulin not provisioned in sandbox"})
	default:
		rec.CoverageApplicable = false
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "tests_coverage", Name: "Code Coverage", Status: "not_applicable", Required: false, Detail: "not applicable for " + desc.WorkloadKind + " workload"})
	}
}

// Publish atomically promotes a verified TRUSTED_VERIFIED receipt, preserving any prior artifact on failure.
func (s *VerifyService) Publish(ctx context.Context, projectID, actorID, receiptID string) (PublishedSourceArtifact, error) {
	rec, err := s.GetReceipt(projectID, receiptID)
	if err != nil {
		return PublishedSourceArtifact{}, ErrReceiptUntrusted
	}
	if rec.Provenance != ProvenanceTrustedVerified || !rec.PublishReady || rec.Status != "passed" {
		return PublishedSourceArtifact{}, ErrReceiptUntrusted
	}
	tree, err := s.src.Tree(ctx, projectID)
	if err != nil {
		return PublishedSourceArtifact{}, err
	}
	if tree.Revision != rec.Revision || tree.TreeDigest != rec.TreeDigest {
		return PublishedSourceArtifact{}, ErrReceiptStale
	}

	zipBytes, zipDigest, expRev, expDigest, fileCount, err := ExportSourceZip(ctx, s.src, projectID, rec.Revision)
	if err != nil {
		return PublishedSourceArtifact{}, err
	}
	if expRev != rec.Revision || expDigest != rec.TreeDigest {
		return PublishedSourceArtifact{}, ErrReceiptStale
	}

	genID := time.Now().UTC().Format("20060102T150405.000000000Z")
	pubBase := filepath.Join(s.projectsDir, projectID, "published")
	genDir := filepath.Join(pubBase, "generations", genID)
	if err := os.MkdirAll(genDir, 0o750); err != nil {
		return PublishedSourceArtifact{}, err
	}
	recRaw, _ := json.MarshalIndent(rec, "", "  ")
	if err := os.WriteFile(filepath.Join(genDir, "verification-receipt.json"), recRaw, 0o600); err != nil {
		_ = os.RemoveAll(genDir)
		return PublishedSourceArtifact{}, err
	}
	if err := os.WriteFile(filepath.Join(genDir, "bundle.zip"), zipBytes, 0o600); err != nil {
		_ = os.RemoveAll(genDir)
		return PublishedSourceArtifact{}, err
	}

	// Re-check canonical source right before atomic pointer swap so concurrent edits never promote stale artifacts.
	treeAfter, err := s.src.Tree(ctx, projectID)
	if err != nil {
		_ = os.RemoveAll(genDir)
		return PublishedSourceArtifact{}, err
	}
	if treeAfter.Revision != rec.Revision || treeAfter.TreeDigest != rec.TreeDigest {
		_ = os.RemoveAll(genDir)
		return PublishedSourceArtifact{}, ErrReceiptStale
	}

	art := PublishedSourceArtifact{
		GenerationID:   genID,
		ProjectID:      projectID,
		Revision:       rec.Revision,
		TreeDigest:     rec.TreeDigest,
		ArtifactDigest: zipDigest,
		ReceiptID:      rec.ID,
		Provenance:     ProvenanceTrustedVerified,
		PublishedBy:    actorID,
		PublishedAt:    time.Now().UTC(),
		FileCount:      fileCount,
	}
	artRaw, _ := json.MarshalIndent(art, "", "  ")
	tmpPtr := filepath.Join(pubBase, "current.json.tmp")
	if err := os.WriteFile(tmpPtr, artRaw, 0o600); err != nil {
		_ = os.RemoveAll(genDir)
		return PublishedSourceArtifact{}, err
	}
	if err := os.Rename(tmpPtr, filepath.Join(pubBase, "current.json")); err != nil {
		_ = os.Remove(tmpPtr)
		_ = os.RemoveAll(genDir)
		return PublishedSourceArtifact{}, err
	}
	return art, nil
}

// CurrentPublished returns the currently promoted verified artifact metadata, if any.
func (s *VerifyService) CurrentPublished(projectID string) (*PublishedSourceArtifact, error) {
	raw, err := os.ReadFile(filepath.Join(s.projectsDir, projectID, "published", "current.json"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var art PublishedSourceArtifact
	if err := json.Unmarshal(raw, &art); err != nil {
		return nil, err
	}
	return &art, nil
}

// ListReceipts returns persisted verification receipts for projectID, newest first.
func (s *VerifyService) ListReceipts(projectID string) ([]SourceVerificationReceipt, error) {
	dir := filepath.Join(s.execRoot, "verify", projectID)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []SourceVerificationReceipt{}, nil
		}
		return nil, err
	}
	var out []SourceVerificationReceipt
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		if raw, rErr := os.ReadFile(filepath.Join(dir, e.Name())); rErr == nil {
			var r SourceVerificationReceipt
			if json.Unmarshal(raw, &r) == nil {
				out = append(out, r)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].IssuedAt.After(out[j].IssuedAt) })
	if len(out) > maxStoredReceiptsPerProj {
		out = out[:maxStoredReceiptsPerProj]
	}
	return out, nil
}

// GetReceipt loads one persisted receipt for projectID.
func (s *VerifyService) GetReceipt(projectID, receiptID string) (SourceVerificationReceipt, error) {
	if strings.ContainsAny(receiptID, `/\..`) || strings.TrimSpace(receiptID) == "" {
		return SourceVerificationReceipt{}, ErrReceiptNotFound
	}
	raw, err := os.ReadFile(filepath.Join(s.execRoot, "verify", projectID, receiptID+".json"))
	if err != nil {
		return SourceVerificationReceipt{}, ErrReceiptNotFound
	}
	var r SourceVerificationReceipt
	if err := json.Unmarshal(raw, &r); err != nil {
		return SourceVerificationReceipt{}, ErrReceiptNotFound
	}
	return r, nil
}

func (s *VerifyService) saveReceipt(projectID string, rec SourceVerificationReceipt) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	dir := filepath.Join(s.execRoot, "verify", projectID)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	p := filepath.Join(dir, rec.ID+".json")
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// ExportSourceZip creates a deterministic ZIP of editable canonical source, excluding secrets, caches, and private metadata.
func ExportSourceZip(ctx context.Context, src *sourcefiles.Service, projectID string, revision int64) ([]byte, string, int64, string, int, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	var rev int64
	var digest, cursor string
	count := 0
	for {
		page, err := src.Checkout(ctx, projectID, sourcefiles.CheckoutRequest{Revision: revision, Cursor: cursor})
		if err != nil {
			return nil, "", 0, "", 0, err
		}
		if rev == 0 {
			rev = page.Revision
			digest = page.TreeDigest
		}
		for _, f := range page.Files {
			clean, cErr := sourcefiles.CleanRelativePath(f.Path)
			if cErr != nil || isExcludedExportPath(clean) {
				continue
			}
			var raw []byte
			if f.Encoding == "base64" {
				raw, err = base64.StdEncoding.DecodeString(f.Content)
				if err != nil {
					return nil, "", 0, "", 0, err
				}
			} else {
				raw = []byte(f.Content)
			}
			fh := &zip.FileHeader{Name: clean, Method: zip.Deflate, Modified: time.Unix(0, 0).UTC()}
			w, wErr := zw.CreateHeader(fh)
			if wErr != nil {
				return nil, "", 0, "", 0, wErr
			}
			if _, wErr := w.Write(raw); wErr != nil {
				return nil, "", 0, "", 0, wErr
			}
			count++
		}
		if !page.HasMore || page.NextCursor == "" {
			break
		}
		cursor = page.NextCursor
	}
	if err := zw.Close(); err != nil {
		return nil, "", 0, "", 0, err
	}
	sum := sha256.Sum256(buf.Bytes())
	return buf.Bytes(), hex.EncodeToString(sum[:]), rev, digest, count, nil
}

func isExcludedExportPath(p string) bool {
	low := strings.ToLower(p)
	base := filepath.Base(low)
	if base == ".env" || strings.HasPrefix(base, ".env.") || strings.HasSuffix(base, ".pem") || strings.HasSuffix(base, ".key") {
		return true
	}
	for _, seg := range []string{".git/", ".mawam/", "node_modules/", "target/", ".venv/", ".execbroker/"} {
		if strings.HasPrefix(low, seg) || strings.Contains(low, "/"+seg) {
			return true
		}
	}
	return false
}

func computeManifestDigest(workDir string) string {
	h := sha256.New()
	for _, name := range []string{"go.mod", "go.sum", "package.json", "package-lock.json", "Cargo.toml", "Cargo.lock", "mawam.workspace.json"} {
		if raw, err := os.ReadFile(filepath.Join(workDir, name)); err == nil {
			h.Write([]byte(name))
			h.Write([]byte{0})
			h.Write(raw)
			h.Write([]byte{0})
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

func checkWorkDirSecurity(workDir, lang string) error {
	var foundSecret string
	_ = filepath.WalkDir(workDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		base := strings.ToLower(d.Name())
		if base == ".env" || strings.HasPrefix(base, ".env.") || strings.HasSuffix(base, ".pem") || strings.HasSuffix(base, ".key") {
			foundSecret = d.Name()
			return errors.New("stop")
		}
		return nil
	})
	if foundSecret != "" {
		return fmt.Errorf("secret file %q must not be committed in publishable source", foundSecret)
	}
	if lang == "rust" {
		if raw, err := os.ReadFile(filepath.Join(workDir, "Cargo.toml")); err == nil {
			if reason := validateCargoTomlSemantic(string(raw)); reason != "" {
				return errors.New(reason)
			}
		}
	}
	return nil
}

func runSandboxedVerifyCmd(ctx context.Context, probe ToolProbe, workDir string, args []string) (string, error) {
	runCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(runCtx, probe.BinaryPath, args...)
	cmd.Dir = workDir
	limits := sandboxd.DefaultRuntimeLimits()
	cmd.Env = buildSanitizedToolEnv(probe, "/sandbox-rw/home", "/sandbox-rw/tmp", "/sandbox-rw", limits.MemoryMB)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	cleanup, err := sandboxd.PrepareIsolatedWorkload("verify", workDir, cmd, sandboxd.SandboxOptions{
		ToolchainDir:     filepath.Dir(probe.BinaryPath),
		ExtraReadPaths:   probe.ReadOnlyPaths,
		TmpDir:           "/sandbox-rw/tmp",
		ReadOnlyWorkDir:  true,
		TmpfsSizeBytes:   defaultActiveQuotaBytes,
		QuotaScratchDirs: sandboxQuotaDirs,
		IsolateNet:       true,
		Limits:           limits,
	})
	if cleanup != nil {
		defer cleanup()
	}
	if err != nil {
		return "", err
	}
	err = cmd.Run()
	s := out.String()
	if len(s) > maxVerifyOutputBytes {
		s = s[:maxVerifyOutputBytes]
	}
	return s, err
}

func parseMaxCoverage(re *regexp.Regexp, out string) (float64, bool) {
	matches := re.FindAllStringSubmatch(out, -1)
	if len(matches) == 0 {
		return 0, false
	}
	best := 0.0
	for _, m := range matches {
		if v, err := strconv.ParseFloat(m[1], 64); err == nil && v >= best {
			best = v
		}
	}
	return best, true
}

func checkBool(id, name string, req, ok bool, detail, passStatus, failStatus string) VerificationCheck {
	if ok {
		return VerificationCheck{ID: id, Name: name, Status: passStatus, Required: req}
	}
	return VerificationCheck{ID: id, Name: name, Status: failStatus, Required: req, Detail: detail}
}
