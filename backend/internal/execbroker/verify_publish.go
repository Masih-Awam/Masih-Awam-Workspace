package execbroker

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/governance"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/workspace"
)

const (
	ProvenanceTrustedVerified   = "TRUSTED_VERIFIED"
	ProvenanceUnverified        = "UNVERIFIED"
	ProvenanceBlockedUnverified = "BLOCKED_UNVERIFIED"
	ProvenanceFailedUnverified  = "FAILED_UNVERIFIED"
	VerifyPolicyVersion         = "m6-failclosed-v5-gov-v3"
	DefaultCoverageThreshold    = 0.0
	maxVerifyOutputBytes        = 128 * 1024
	maxStoredReceiptsPerProj    = 30
	maxRetainedGenerations      = 5
	maxConcurrentVerifies       = 2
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

// VerifyRequest describes a human or scoped MCP verification run.
type VerifyRequest struct {
	ProjectID        string
	ActorID          string
	CredentialID     string
	GrantID          string
	IsOwner          bool
	ExpectedRevision int64
	ExpectedDigest   string
	Component        string
}

// CoverageScopeMetric records measured coverage for an individual package or source file.
type CoverageScopeMetric struct {
	Scope        string   `json:"scope"`
	StatementPct *float64 `json:"statementPercent,omitempty"`
	LinePct      *float64 `json:"linePercent,omitempty"`
	BranchPct    *float64 `json:"branchPercent,omitempty"`
	FunctionPct  *float64 `json:"functionPercent,omitempty"`
	Passed       bool     `json:"passed"`
}

// SourceVerificationReceipt is a revision-bound, server-evaluated verification receipt.
type SourceVerificationReceipt struct {
	SchemaVersion           int                        `json:"schemaVersion"`
	PolicyVersion           string                     `json:"policyVersion"`
	GovernancePolicyVersion string                     `json:"governancePolicyVersion,omitempty"`
	SBOMDigest              string                     `json:"sbomDigest,omitempty"`
	ID                      string                     `json:"id"`
	ProjectID               string                     `json:"projectId"`
	Revision                int64                      `json:"revision"`
	TreeDigest              string                     `json:"treeDigest"`
	ManifestDigest          string                     `json:"manifestDigest"`
	NestedManifestPaths     []string                   `json:"nestedManifestPaths,omitempty"`
	GoWorkspace             *workspace.GoWorkspaceInfo `json:"goWorkspace,omitempty"`
	ToolchainDigests        map[string]string          `json:"toolchainDigests,omitempty"`
	WorkloadKind            string                     `json:"workloadKind"`
	Profile                 string                     `json:"profile"`
	Provenance              string                     `json:"provenance"`
	Status                  string                     `json:"status"` // "passed" | "failed" | "blocked" | "stale"
	Stale                   bool                       `json:"stale,omitempty"`
	PublishReady            bool                       `json:"publishReady"`
	CoveragePercent         *float64                   `json:"coveragePercent,omitempty"`
	CoverageApplicable      bool                       `json:"coverageApplicable"`
	CoverageThreshold       float64                    `json:"coverageThreshold"`
	CoverageScopes          []CoverageScopeMetric      `json:"coverageScopes,omitempty"`
	RequiredCheckIDs        []string                   `json:"requiredCheckIds"`
	Checks                  []VerificationCheck        `json:"checks"`
	ReceiptDigest           string                     `json:"receiptDigest"`
	IssuedBy                string                     `json:"issuedBy"`
	IssuedAt                time.Time                  `json:"issuedAt"`
}

// PublishedSourceArtifact records the atomically promoted immutable High-Code artifact.
type PublishedSourceArtifact struct {
	GenerationID   string    `json:"generationId"`
	ProjectID      string    `json:"projectId"`
	Revision       int64     `json:"revision"`
	TreeDigest     string    `json:"treeDigest"`
	ArtifactDigest string    `json:"artifactDigest"`
	ReceiptID      string    `json:"receiptId"`
	ReceiptDigest  string    `json:"receiptDigest"`
	Provenance     string    `json:"provenance"`
	PublishedBy    string    `json:"publishedBy"`
	PublishedAt    time.Time `json:"publishedAt"`
	FileCount      int       `json:"fileCount"`
}

// VerifyService executes trusted source-first verification, issues receipts, and promotes verified artifacts atomically.
// TrustedAttestationVerifier verifies an out-of-process, host-signed in-toto/SLSA attestation
// bound to the exact artifact and SBOM digests. When nil, trusted_evidence_boundary fails closed.
type TrustedAttestationVerifier interface {
	VerifyAttestation(ctx context.Context, rec *SourceVerificationReceipt) (detail string, err error)
}

type VerifyService struct {
	src                 *sourcefiles.Service
	projectsDir         string
	execRoot            string
	caches              *CacheCoordinator
	grants              *GrantStore
	attestationVerifier TrustedAttestationVerifier
	mu                  sync.Mutex
	activeByProj        map[string]bool
	activeTotal         int
	activeCancels       map[string][]context.CancelFunc
	beforeSwapHook      func()
	receiptKeyMu        sync.Mutex
	receiptKey          []byte
	receiptKeyErr       error
}

// receiptKnownKeys records server-side receipt signing keys loaded by VerifyService instances
// so legacy package-level validation helpers can verify HMAC-bound receipts without exposing keys.
var (
	receiptKnownKeysMu sync.RWMutex
	receiptKnownKeys   = map[string][]byte{}
)

// NewVerifyService constructs a VerifyService rooted at projectsDir and execRoot.
func NewVerifyService(src *sourcefiles.Service, projectsDir, execRoot string, caches *CacheCoordinator) *VerifyService {
	if caches == nil {
		caches = NewCacheCoordinator(execRoot)
	}
	return &VerifyService{
		src:           src,
		projectsDir:   projectsDir,
		execRoot:      execRoot,
		caches:        caches,
		activeByProj:  map[string]bool{},
		activeCancels: map[string][]context.CancelFunc{},
	}
}

// SetGrants attaches the scoped GrantStore for MCP agent verification admission and revocation cancellation.
// ensureReceiptKey loads (or initializes once) the persistent HMAC key used to authenticate
// verification receipts. Missing key material is created atomically with 0600 permissions;
// unreadable or malformed key files fail closed.
func (s *VerifyService) ensureReceiptKey() ([]byte, error) {
	s.receiptKeyMu.Lock()
	defer s.receiptKeyMu.Unlock()
	if len(s.receiptKey) == 32 {
		return s.receiptKey, nil
	}
	if s.receiptKeyErr != nil {
		return nil, s.receiptKeyErr
	}
	if strings.TrimSpace(s.execRoot) == "" {
		s.receiptKeyErr = errors.New("verification receipt key root is not configured")
		return nil, s.receiptKeyErr
	}
	keyPath := filepath.Join(s.execRoot, "verify", "receipt.key")
	raw, err := os.ReadFile(keyPath)
	if errors.Is(err, os.ErrNotExist) {
		raw = make([]byte, 32)
		if _, rErr := rand.Read(raw); rErr != nil {
			s.receiptKeyErr = fmt.Errorf("generate verification receipt key: %w", rErr)
			return nil, s.receiptKeyErr
		}
		if err := os.MkdirAll(filepath.Dir(keyPath), 0o750); err != nil {
			s.receiptKeyErr = err
			return nil, err
		}
		tmp := keyPath + ".tmp"
		if err := writeSyncedFile(tmp, raw, 0o600); err != nil {
			s.receiptKeyErr = err
			return nil, err
		}
		if err := os.Rename(tmp, keyPath); err != nil {
			_ = os.Remove(tmp)
			s.receiptKeyErr = err
			return nil, err
		}
	} else if err != nil {
		s.receiptKeyErr = fmt.Errorf("read verification receipt key: %w", err)
		return nil, s.receiptKeyErr
	}
	if len(raw) != 32 {
		s.receiptKeyErr = errors.New("verification receipt key is invalid")
		return nil, s.receiptKeyErr
	}
	s.receiptKey = append([]byte(nil), raw...)
	receiptKnownKeysMu.Lock()
	receiptKnownKeys[string(raw)] = append([]byte(nil), raw...)
	receiptKnownKeysMu.Unlock()
	return s.receiptKey, nil
}

func receiptDigestWithKey(rec SourceVerificationReceipt, key []byte) string {
	copyRec := rec
	copyRec.ReceiptDigest = ""
	copyRec.Stale = false
	raw, _ := json.Marshal(copyRec)
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(raw)
	return hex.EncodeToString(mac.Sum(nil))
}

// computeReceiptDigest signs the receipt with this service's persistent HMAC key.
func (s *VerifyService) computeReceiptDigest(rec SourceVerificationReceipt) (string, error) {
	key, err := s.ensureReceiptKey()
	if err != nil {
		return "", err
	}
	return receiptDigestWithKey(rec, key), nil
}

func (s *VerifyService) validateReceiptForPromotion(projectID string, rec SourceVerificationReceipt) error {
	key, err := s.ensureReceiptKey()
	if err != nil {
		return ErrReceiptUntrusted
	}
	return validateReceiptForPromotionWithKey(projectID, rec, []byte(key))
}

func (s *VerifyService) SetGrants(gs *GrantStore) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.grants = gs
}

// CancelByGrant cancels any in-flight verification bound to grantID.
func (s *VerifyService) CancelByGrant(grantID string) {
	s.mu.Lock()
	cancels := s.activeCancels[grantID]
	delete(s.activeCancels, grantID)
	s.mu.Unlock()
	for _, fn := range cancels {
		fn()
	}
}

func (s *VerifyService) acquireVerifySlot(projectID, grantID string, cancel context.CancelFunc) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.activeByProj[projectID] || s.activeTotal >= maxConcurrentVerifies {
		return ErrConcurrencyLimit
	}
	s.activeByProj[projectID] = true
	s.activeTotal++
	if grantID != "" && cancel != nil {
		s.activeCancels[grantID] = append(s.activeCancels[grantID], cancel)
	}
	return nil
}

func (s *VerifyService) releaseVerifySlot(projectID, grantID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.activeByProj, projectID)
	if s.activeTotal > 0 {
		s.activeTotal--
	}
	if grantID != "" {
		delete(s.activeCancels, grantID)
	}
}

// Verify checks out the committed source revision, runs server-owned sandboxed gates, and persists a receipt.
func (s *VerifyService) Verify(ctx context.Context, req VerifyRequest) (SourceVerificationReceipt, error) {
	if s.src == nil {
		return SourceVerificationReceipt{}, errors.New("source service is not configured")
	}
	runID := "ver-" + uuid.NewString()[:12]
	workDir := filepath.Join(s.execRoot, "verify-work", req.ProjectID, runID)
	if err := os.MkdirAll(workDir, 0o750); err != nil {
		return SourceVerificationReceipt{}, err
	}
	defer func() { _ = os.RemoveAll(workDir) }()

	if strings.TrimSpace(req.Component) != "" {
		return SourceVerificationReceipt{}, fmt.Errorf("%w: component-scoped grants are not permitted for project-wide source verification; issue a project-wide grant (component omitted)", ErrPolicyDenied)
	}
	rev, digest, err := checkoutToWorkDir(ctx, s.src, req.ProjectID, workDir)
	if err != nil {
		return SourceVerificationReceipt{}, err
	}
	if (req.ExpectedRevision > 0 && req.ExpectedRevision != rev) || (req.ExpectedDigest != "" && req.ExpectedDigest != digest) {
		return SourceVerificationReceipt{
			SchemaVersion: 2, PolicyVersion: VerifyPolicyVersion, ID: runID, ProjectID: req.ProjectID,
			Revision: rev, TreeDigest: digest, Provenance: ProvenanceUnverified, Status: "stale", Stale: true,
			PublishReady: false, CoverageThreshold: DefaultCoverageThreshold, IssuedBy: req.ActorID, IssuedAt: time.Now().UTC(),
		}, nil
	}

	var grantLease *AdmissionLease
	if !req.IsOwner {
		if s.grants == nil {
			return SourceVerificationReceipt{}, ErrGrantDenied
		}
		lease, gErr := s.grants.AcquireAdmission(ctx, AuthorizeGrantRequest{
			GrantID:           req.GrantID,
			ActorID:           req.ActorID,
			CredentialID:      req.CredentialID,
			ProjectID:         req.ProjectID,
			Capability:        CapabilitySandboxDev,
			TaskID:            "verify",
			ExecutionLocation: "sandbox",
			Revision:          rev,
			TreeDigest:        digest,
		})
		if gErr != nil {
			return SourceVerificationReceipt{}, gErr
		}
		grantLease = lease
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	effectiveGrantID := req.GrantID
	if grantLease != nil {
		effectiveGrantID = grantLease.Grant.ID
	}
	if err := s.acquireVerifySlot(req.ProjectID, effectiveGrantID, cancel); err != nil {
		return SourceVerificationReceipt{}, err
	}
	defer s.releaseVerifySlot(req.ProjectID, effectiveGrantID)

	desc, err := DescribeWorkloadFromDir(workDir, req.ProjectID, rev, digest)
	if err != nil {
		return SourceVerificationReceipt{}, err
	}
	dt, err := scanWorkDirTree(workDir)
	if err != nil {
		return SourceVerificationReceipt{}, err
	}
	caps := DiscoverCapabilities()
	manDigest := computeManifestsDigest(workDir, dt.NestedManifestPaths)
	tcDigests := map[string]string{}
	for k, p := range caps.Toolchains {
		if p.BinarySHA256 != "" {
			tcDigests[k] = p.BinarySHA256
		}
	}

	rec := SourceVerificationReceipt{
		SchemaVersion: 2, PolicyVersion: VerifyPolicyVersion, GovernancePolicyVersion: governance.PolicyVersion,
		ID: runID, ProjectID: req.ProjectID,
		Revision: rev, TreeDigest: digest, ManifestDigest: manDigest, NestedManifestPaths: dt.NestedManifestPaths,
		ToolchainDigests: tcDigests, WorkloadKind: desc.WorkloadKind, Profile: desc.Profile,
		Provenance: ProvenanceUnverified, CoverageThreshold: DefaultCoverageThreshold,
		IssuedBy: req.ActorID, IssuedAt: time.Now().UTC(),
	}

	strictOK, _ := StrictExecutionReady(caps.Sandbox)
	s.evaluateServerOwnedGates(runCtx, &rec, caps, desc, dt, workDir, strictOK)

	hasFail, hasBlock := false, false
	for _, c := range rec.Checks {
		if !c.Required {
			continue
		}
		rec.RequiredCheckIDs = append(rec.RequiredCheckIDs, c.ID)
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
		rec.Provenance = ProvenanceFailedUnverified
	case hasBlock:
		rec.Status = "blocked"
		rec.Provenance = ProvenanceBlockedUnverified
	default:
		rec.Status = "passed"
		rec.PublishReady = true
		rec.Provenance = ProvenanceTrustedVerified
	}
	digestValue, digestErr := s.computeReceiptDigest(rec)
	if digestErr != nil {
		return SourceVerificationReceipt{}, digestErr
	}
	rec.ReceiptDigest = digestValue

	if err := s.saveReceipt(req.ProjectID, rec); err != nil {
		return SourceVerificationReceipt{}, err
	}
	return rec, nil
}

func validateReceiptForPromotionWithKey(projectID string, rec SourceVerificationReceipt, key []byte) error {
	if rec.ProjectID != projectID || rec.PolicyVersion != VerifyPolicyVersion || rec.GovernancePolicyVersion != governance.PolicyVersion || rec.Provenance != ProvenanceTrustedVerified {
		return ErrReceiptUntrusted
	}
	if len(key) != 32 || rec.ReceiptDigest == "" {
		return ErrReceiptUntrusted
	}
	expected := receiptDigestWithKey(rec, key)
	if !hmac.Equal([]byte(strings.ToLower(rec.ReceiptDigest)), []byte(expected)) {
		return ErrReceiptUntrusted
	}
	if !rec.PublishReady || rec.Status != "passed" || len(rec.RequiredCheckIDs) == 0 {
		return ErrReceiptUntrusted
	}
	byID := map[string]VerificationCheck{}
	for _, c := range rec.Checks {
		byID[c.ID] = c
		if c.Required && c.Status != "passed" {
			return ErrReceiptUntrusted
		}
	}
	for _, reqID := range rec.RequiredCheckIDs {
		c, ok := byID[reqID]
		if !ok || !c.Required || c.Status != "passed" {
			return ErrReceiptUntrusted
		}
	}
	return nil
}

// computeReceiptDigest is retained for package tests; production receipts always use the
// per-service keyed HMAC via (*VerifyService).computeReceiptDigest. Without a key it returns
// the empty string so unkeyed SHA-256 receipts can never verify.
func computeReceiptDigest(rec SourceVerificationReceipt) string {
	receiptKnownKeysMu.RLock()
	defer receiptKnownKeysMu.RUnlock()
	// Deterministic legacy helper for tests with an active service key is not safe to guess;
	// prefer the service method. Return empty to prevent keyless receipt creation.
	_ = rec
	return ""
}

// validateReceiptForPromotion accepts only HMAC-signed receipts matching a key loaded by an
// active VerifyService instance.
func validateReceiptForPromotion(projectID string, rec SourceVerificationReceipt) error {
	receiptKnownKeysMu.RLock()
	defer receiptKnownKeysMu.RUnlock()
	for _, key := range receiptKnownKeys {
		if validateReceiptForPromotionWithKey(projectID, rec, key) == nil {
			return nil
		}
	}
	return ErrReceiptUntrusted
}

// Publish atomically promotes a verified TRUSTED_VERIFIED receipt under the project source write lock.
func (s *VerifyService) Publish(ctx context.Context, projectID, actorID, receiptID string) (PublishedSourceArtifact, error) {
	rec, err := s.GetReceipt(projectID, receiptID)
	if err != nil {
		return PublishedSourceArtifact{}, ErrReceiptUntrusted
	}
	if err := s.validateReceiptForPromotion(projectID, rec); err != nil {
		return PublishedSourceArtifact{}, err
	}

	zipBytes, zipDigest, expRev, expDigest, fileCount, err := ExportSourceZip(ctx, s.src, projectID, rec.Revision)
	if err != nil {
		return PublishedSourceArtifact{}, err
	}
	if expRev != rec.Revision || expDigest != rec.TreeDigest {
		return PublishedSourceArtifact{}, ErrReceiptStale
	}

	genID := time.Now().UTC().Format("20060102T150405.000000000Z") + "-" + uuid.NewString()[:8]
	pubBase := filepath.Join(s.projectsDir, projectID, "published")
	genDir := filepath.Join(pubBase, "generations", genID)
	if err := os.MkdirAll(genDir, 0o750); err != nil {
		return PublishedSourceArtifact{}, err
	}
	recRaw, _ := json.MarshalIndent(rec, "", "  ")
	if err := writeSyncedFile(filepath.Join(genDir, "verification-receipt.json"), recRaw, 0o600); err != nil {
		_ = os.RemoveAll(genDir)
		return PublishedSourceArtifact{}, err
	}
	if err := writeSyncedFile(filepath.Join(genDir, "bundle.zip"), zipBytes, 0o600); err != nil {
		_ = os.RemoveAll(genDir)
		return PublishedSourceArtifact{}, err
	}

	if s.beforeSwapHook != nil {
		s.beforeSwapHook()
	}

	var promoted PublishedSourceArtifact
	swapped := false
	lockErr := s.src.WithProjectWriteLock(ctx, projectID, func(curRev int64, curDigest string) error {
		if curRev != rec.Revision || curDigest != rec.TreeDigest {
			return ErrReceiptStale
		}
		art := PublishedSourceArtifact{
			GenerationID: genID, ProjectID: projectID, Revision: rec.Revision, TreeDigest: rec.TreeDigest,
			ArtifactDigest: zipDigest, ReceiptID: rec.ID, ReceiptDigest: rec.ReceiptDigest,
			Provenance: ProvenanceTrustedVerified, PublishedBy: actorID, PublishedAt: time.Now().UTC(), FileCount: fileCount,
		}
		artRaw, _ := json.MarshalIndent(art, "", "  ")
		if err := writeSyncedFile(filepath.Join(genDir, "manifest.json"), artRaw, 0o600); err != nil {
			return err
		}
		if err := syncDir(genDir); err != nil {
			return err
		}
		tmpPtr := filepath.Join(pubBase, "current."+genID+".tmp")
		if err := writeSyncedFile(tmpPtr, artRaw, 0o600); err != nil {
			_ = os.Remove(tmpPtr)
			return err
		}
		if err := os.Rename(tmpPtr, filepath.Join(pubBase, "current.json")); err != nil {
			_ = os.Remove(tmpPtr)
			return err
		}
		swapped = true
		if err := syncDir(pubBase); err != nil {
			return err
		}
		promoted = art
		pruneOldGenerations(pubBase, genID)
		return nil
	})
	if lockErr != nil {
		if !swapped {
			_ = os.RemoveAll(genDir)
		}
		return PublishedSourceArtifact{}, lockErr
	}
	return promoted, nil
}

func syncDir(dir string) error {
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	err = f.Sync()
	if cErr := f.Close(); err == nil {
		err = cErr
	}
	return err
}

func writeSyncedFile(path string, data []byte, perm os.FileMode) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func pruneOldGenerations(pubBase, activeID string) {
	gensDir := filepath.Join(pubBase, "generations")
	entries, err := os.ReadDir(gensDir)
	if err != nil || len(entries) <= maxRetainedGenerations {
		return
	}
	protected := map[string]bool{}
	if activeID != "" {
		protected[activeID] = true
	}
	if raw, rErr := os.ReadFile(filepath.Join(pubBase, "current.json")); rErr == nil {
		var cur PublishedSourceArtifact
		if json.Unmarshal(raw, &cur) == nil && cur.GenerationID != "" {
			protected[cur.GenerationID] = true
		}
	}
	cutoff := time.Now().Add(-2 * time.Minute)
	var names []string
	for _, e := range entries {
		if !e.IsDir() || protected[e.Name()] {
			continue
		}
		if info, iErr := e.Info(); iErr == nil && info.ModTime().After(cutoff) {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)
	for len(names) > maxRetainedGenerations-1 {
		_ = os.RemoveAll(filepath.Join(gensDir, names[0]))
		names = names[1:]
	}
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

// ListReceipts returns persisted verification receipts for projectID, newest first, with live stale status.
func (s *VerifyService) ListReceipts(projectID string) ([]SourceVerificationReceipt, error) {
	dir := filepath.Join(s.execRoot, "verify", projectID)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []SourceVerificationReceipt{}, nil
		}
		return nil, err
	}
	var curRev int64
	var curDigest string
	if s.src != nil {
		if tree, tErr := s.src.Tree(context.Background(), projectID); tErr == nil {
			curRev, curDigest = tree.Revision, tree.TreeDigest
		}
	}
	var out []SourceVerificationReceipt
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		if raw, rErr := os.ReadFile(filepath.Join(dir, e.Name())); rErr == nil {
			var r SourceVerificationReceipt
			if json.Unmarshal(raw, &r) == nil {
				if r.PolicyVersion != VerifyPolicyVersion || r.GovernancePolicyVersion != governance.PolicyVersion {
					r.Stale = true
					r.PublishReady = false
				}
				if curRev > 0 && (r.Revision != curRev || r.TreeDigest != curDigest) {
					r.Stale = true
				}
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
	if err := writeSyncedFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// ExportSourceZip creates a deterministic ZIP of editable canonical source, verifying file SHA-256 digests
// against the immutable checkout manifest and excluding secrets, caches, and private metadata.
func ExportSourceZip(ctx context.Context, src *sourcefiles.Service, projectID string, revision int64) ([]byte, string, int64, string, int, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	var rev int64
	var digest, cursor string
	count := 0
	for {
		page, err := src.Checkout(ctx, projectID, sourcefiles.CheckoutRequest{Revision: revision, Cursor: cursor, MaxBytes: sourcefiles.MaxCheckoutBytes})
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
			if f.SHA256 != "" {
				sum := sha256.Sum256(raw)
				if hex.EncodeToString(sum[:]) != f.SHA256 {
					return nil, "", 0, "", 0, fmt.Errorf("checkout digest mismatch on %s", clean)
				}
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
