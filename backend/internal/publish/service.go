package publish

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/governance"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandbox"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

// Service orchestrates the unified Studio REST and HTTP MCP publish pipeline.
type Service struct {
	deps  Dependencies
	store *Store
}

// NewService constructs a publish Service backed by deps and an atomic artifact store.
func NewService(deps Dependencies) *Service {
	return &Service{
		deps:  deps,
		store: NewStore(deps.ProjectsDir, deps.Projects),
	}
}

// Store returns the underlying crash-consistent artifact store.
func (s *Service) Store() *Store {
	return s.store
}

// RevalidateFunc returns a callback that captures the current full snapshot digest for a project.
func (s *Service) RevalidateFunc(projectID string) func(context.Context) (string, error) {
	return func(ctx context.Context) (string, error) {
		prep, _, _, err := CaptureSnapshot(ctx, s.deps, projectID)
		if err != nil {
			return "", err
		}
		return prep.Snapshot.SnapshotDigest, nil
	}
}

type lockedProjectStore struct {
	base   ProjectStore
	locked map[string]*domain.Project
}

func (l lockedProjectStore) ProjectByID(ctx context.Context, id string) (*domain.Project, error) {
	if p, ok := l.locked[id]; ok {
		if p == nil {
			return nil, domain.ErrNotFound
		}
		return p, nil
	}
	if l.base == nil {
		return nil, domain.ErrNotFound
	}
	return l.base.ProjectByID(ctx, id)
}

// RevalidateLockedFunc captures the full snapshot digest using pre-locked project snapshots
// so PersistAndPromote can verify primary model, imported DBs, design systems, migrations,
// and external assets inside WithProjectsCommitLock without re-acquiring store locks.
func (s *Service) RevalidateLockedFunc(projectID string) func(context.Context, map[string]*domain.Project) (string, error) {
	return func(ctx context.Context, locked map[string]*domain.Project) (string, error) {
		lockedDeps := s.deps
		lockedDeps.Projects = lockedProjectStore{base: s.deps.Projects, locked: locked}
		prep, _, _, err := CaptureSnapshot(ctx, lockedDeps, projectID)
		if err != nil {
			return "", err
		}
		return prep.Snapshot.SnapshotDigest, nil
	}
}

// Publish executes snapshot capture, validation, codegen, sandbox verification,
// coverage evaluation, gate evaluation, and atomic revision-bound promotion.
func (s *Service) Publish(ctx context.Context, req Request) (Artifact, error) {
	prep, state, msg, err := CaptureSnapshot(ctx, s.deps, req.ProjectID)
	if err != nil {
		return Artifact{}, err
	}
	if state != "" {
		return Artifact{
			OK:                 false,
			Generated:          false,
			Verified:           false,
			PublishReady:       false,
			VerificationStatus: string(state),
			ArtifactState:      state,
			Stack:              prep.Project.StackID,
			Framework:          prep.IR.FrameworkID,
			Message:            msg,
		}, nil
	}

	if (req.Bind.ExpectedDigest != "" && req.Bind.ExpectedDigest != prep.Snapshot.ModelDigest && req.Bind.ExpectedDigest != prep.Snapshot.SnapshotDigest) ||
		(req.Bind.ExpectedRevision != "" && req.Bind.ExpectedRevision != prep.Snapshot.SnapshotDigest && req.Bind.ExpectedRevision != strconv.FormatInt(prep.Snapshot.ProjectVersion, 10)) ||
		(req.Bind.BaseRevision != "" && req.Bind.BaseRevision != prep.Snapshot.SnapshotDigest && req.Bind.BaseRevision != prep.Project.ID && req.Bind.BaseRevision != strconv.FormatInt(prep.Snapshot.ProjectVersion, 10)) ||
		(req.Bind.CandidateDigest != "" && req.Bind.CandidateDigest != prep.Snapshot.ModelDigest && req.Bind.CandidateDigest != prep.Snapshot.SnapshotDigest) {
		return Artifact{
			OK:                 false,
			Generated:          false,
			Verified:           false,
			PublishReady:       false,
			Stale:              true,
			VerificationStatus: string(StateStale),
			ArtifactState:      StateStale,
			Snapshot:           &prep.Snapshot,
			Stack:              prep.IR.StackID,
			Framework:          prep.IR.FrameworkID,
			Message:            "Project model or dependencies changed before publish started (expected revision/digest mismatch).",
		}, nil
	}

	errCount, warnCount := countDiagnostics(prep.Diagnostics)
	if errCount > 0 || warnCount > 0 || len(prep.MissingAssets) > 0 {
		checks := buildValidationBlockedChecks(errCount, warnCount, len(prep.MissingAssets))
		return Artifact{
			OK:                 false,
			Generated:          false,
			Verified:           false,
			PublishReady:       false,
			VerificationStatus: string(StateBlockedByValidation),
			ArtifactState:      StateBlockedByValidation,
			Snapshot:           &prep.Snapshot,
			Stack:              prep.IR.StackID,
			Framework:          prep.IR.FrameworkID,
			Checks:             checks,
			Diagnostics:        prep.Diagnostics,
			MissingAssets:      prep.MissingAssets,
			Message:            "Fix all validation errors/warnings and missing assets before running 1-Click Publish.",
		}, nil
	}

	genStart := time.Now()
	files, genErr := GenerateFiles(ctx, s.deps, prep)
	if genErr != nil {
		return Artifact{
			OK:                 false,
			Generated:          false,
			Verified:           false,
			PublishReady:       false,
			VerificationStatus: string(StateCodegenFailed),
			ArtifactState:      StateCodegenFailed,
			Snapshot:           &prep.Snapshot,
			Stack:              prep.IR.StackID,
			Framework:          prep.IR.FrameworkID,
			Message:            genErr.Error(),
		}, nil
	}
	genStep := toolchain.VerifyStep{
		Name:       "Generate IR & Code",
		OK:         true,
		DurationMs: time.Since(genStart).Milliseconds(),
		Output:     prep.IR.StackID + " / " + prep.IR.FrameworkID,
	}

	var routes []string
	if prep.IsFrontend || prep.IsFullstack {
		routes = PreviewRoutes(prep.IR, prep.IsFullstack)
	}

	var verifyRes toolchain.VerifyResult
	var toolchainState ArtifactState
	var toolchainMsg string
	if s.deps.Sandbox == nil {
		toolchainState = StateUnverified
		toolchainMsg = "Sandbox is not configured on this server; cannot run 1-Click Publish verification."
		verifyRes = toolchain.VerifyResult{OK: false, Files: files, Message: toolchainMsg}
	} else {
		var verifyErr error
		verifyRes, verifyErr = s.deps.Sandbox.VerifyToolchain(ctx, prep.VerifyStack, files, routes)
		switch {
		case errors.Is(verifyErr, sandbox.ErrToolchainNotInstalled):
			toolchainState = StateToolchainNotInstalled
			toolchainMsg = "Node.js toolchain is not installed in the sandbox. Click Install Node.js to format, lint, typecheck, and run unit tests."
			verifyRes = toolchain.VerifyResult{OK: false, Files: files, Message: toolchainMsg}
		case errors.Is(verifyErr, sandbox.ErrNotConfigured):
			toolchainState = StateUnverified
			toolchainMsg = "Generated code (unverified: sandbox not configured)."
			verifyRes = toolchain.VerifyResult{OK: false, Files: files, Message: toolchainMsg}
		case verifyErr != nil:
			return Artifact{}, verifyErr
		}
	}

	if len(verifyRes.Files) == 0 {
		verifyRes.Files = files
	}
	covEv, covPct, covWarn, covStep, covCheck := EvaluateCoverage(prep.IR, verifyRes)
	gates := EvaluateGates(prep, verifyRes, covCheck, routes, toolchainState, toolchainMsg)

	allSteps := append([]toolchain.VerifyStep{genStep}, verifyRes.Steps...)
	allSteps = append(allSteps, covStep)
	finalFiles := verifyRes.Files
	if len(finalFiles) == 0 {
		finalFiles = files
	}
	manifests := map[string][]byte{}
	for _, f := range finalFiles {
		manifests[f.Path] = []byte(f.Content)
	}
	_, _, sbomDigest, _ := governance.BuildCycloneDXSBOM(prep.Project.Name, manifests)

	zipBytes, zipErr := codegen.BuildZIP(finalFiles)
	if zipErr != nil {
		return Artifact{}, fmt.Errorf("failed to package generated code archive: %w", zipErr)
	}
	artifactDigest := sha256Hex(zipBytes)
	runID := uuid.NewString()
	genID := time.Now().UTC().Format("20060102T150405.000000000Z") + "-" + runID[:8]

	reqEvidence := make(map[string]string, len(req.Bind.RequirementIDs))
	caseStatusByID := make(map[string]string, len(verifyRes.Cases))
	for _, c := range verifyRes.Cases {
		if c.CaseID != "" {
			caseStatusByID[c.CaseID] = c.Status
		}
		if c.SuiteID != "" {
			if prev, ok := caseStatusByID[c.SuiteID]; !ok || prev == "passed" {
				caseStatusByID[c.SuiteID] = c.Status
			}
		}
	}
	checkStatusByID := make(map[string]CheckStatus, len(gates.Checks))
	for _, ch := range gates.Checks {
		checkStatusByID[ch.ID] = ch.Status
	}
	for _, rid := range req.Bind.RequirementIDs {
		trimmed := strings.TrimSpace(rid)
		if trimmed == "" {
			continue
		}
		if st, ok := caseStatusByID[trimmed]; ok {
			if st == "passed" {
				reqEvidence[trimmed] = "passed"
			} else {
				reqEvidence[trimmed] = "failed"
			}
		} else if chSt, ok := checkStatusByID[trimmed]; ok {
			reqEvidence[trimmed] = string(chSt)
		}
	}

	receipt := BuildServerVerifiedReceipt(ServerReceiptInput{
		AccountID:               req.AccountID,
		ProjectID:               prep.Project.ID,
		ContractRevision:        req.Bind.ContractRevision,
		ContractDigest:          req.Bind.ContractDigest,
		BaseRevision:            req.Bind.BaseRevision,
		AppliedRevision:         prep.Snapshot.SnapshotDigest,
		CandidateDigest:         req.Bind.CandidateDigest,
		GenerationRunID:         req.Bind.GenerationRunID,
		RunID:                   runID,
		IssuedAt:                time.Now().UTC().Format(time.RFC3339),
		SnapshotDigest:          prep.Snapshot.SnapshotDigest,
		ArtifactDigest:          artifactDigest,
		SBOMDigest:              sbomDigest,
		Verified:                gates.Verified,
		Applied:                 false,
		ToolchainAvailable:      toolchainState == "",
		CompilerDiagnostics:     gates.CompilerDiagnostics,
		CompilerWarnings:        gates.CompilerWarnings,
		TestsPassed:             gates.TestsPassed,
		ExactCoverage:           covEv,
		MeaningfulAssertions:    0,
		UnavailableCapabilities: gates.UnavailableCapabilities,
		BrowserVerified:         gates.BrowserVerified,
		BrowserErrors:           gates.BrowserErrors,
		Viewports:               gates.Viewports,
		RequirementIDs:          req.Bind.RequirementIDs,
		RequirementEvidence:     reqEvidence,
	})
	if verifyRes.Coverage != nil {
		receipt.MeaningfulAssertions = verifyRes.Coverage.Assertions
	}

	msgOut := verifyRes.Message
	if msgOut == "" && toolchainMsg != "" {
		msgOut = toolchainMsg
	}

	art := Artifact{
		OK:                  gates.Verified,
		Generated:           true,
		Verified:            gates.Verified,
		PublishReady:        gates.PublishReady,
		VerificationStatus:  gates.Status,
		ArtifactState:       gates.ArtifactState,
		GenerationID:        genID,
		ArtifactDigest:      artifactDigest,
		Snapshot:            &prep.Snapshot,
		Stack:               prep.IR.StackID,
		Framework:           prep.IR.FrameworkID,
		Steps:               allSteps,
		Checks:              gates.Checks,
		Files:               finalFiles,
		HasZip:              len(zipBytes) > 0,
		GeneratedAt:         time.Now().UTC(),
		Message:             msgOut,
		CoveragePercent:     covPct,
		CoverageWarning:     covWarn,
		BrowserErrors:       gates.BrowserErrors,
		Diagnostics:         prep.Diagnostics,
		MissingAssets:       prep.MissingAssets,
		VerificationReceipt: &receipt,
	}

	art, persistErr := s.store.PersistAndPromote(ctx, prep.Project.ID, prep.Snapshot, art, finalFiles, zipBytes, prep.RuntimeEnv, s.RevalidateLockedFunc(prep.Project.ID))
	if persistErr != nil {
		return art, persistErr
	}
	return art, nil
}

func countDiagnostics(diags []studio.Diagnostic) (errCount, warnCount int) {
	for _, d := range diags {
		switch d.Severity {
		case "error":
			errCount++
		case "warning":
			warnCount++
		}
	}
	return errCount, warnCount
}

func buildValidationBlockedChecks(errCount, warnCount, missingAssets int) []CheckResult {
	var valParts []string
	if errCount > 0 {
		valParts = append(valParts, "validation errors present")
	}
	if warnCount > 0 {
		valParts = append(valParts, "validation warnings present")
	}
	valStatus := CheckPassed
	if len(valParts) > 0 {
		valStatus = CheckFailed
	}
	assetStatus := CheckPassed
	assetDetail := ""
	if missingAssets > 0 {
		assetStatus = CheckFailed
		assetDetail = "missing referenced assets"
	}
	skipDetail := "Skipped because validation/assets check failed."
	return []CheckResult{
		{ID: "validation", Name: "validation", Status: valStatus, Required: true, Detail: strings.Join(valParts, "; ")},
		{ID: "assets", Name: "assets", Status: assetStatus, Required: true, Detail: assetDetail},
		{ID: "codegen", Name: "codegen", Status: CheckSkipped, Required: true, Detail: skipDetail},
		{ID: "build", Name: "build", Status: CheckSkipped, Required: true, Detail: skipDetail},
		{ID: "lint", Name: "lint", Status: CheckSkipped, Required: true, Detail: skipDetail},
		{ID: "tests", Name: "tests", Status: CheckSkipped, Required: true, Detail: skipDetail},
		{ID: "coverage", Name: "coverage", Status: CheckSkipped, Required: true, Detail: skipDetail},
		{ID: "security", Name: "security", Status: CheckSkipped, Required: true, Detail: skipDetail},
		{ID: "browser", Name: "browser", Status: CheckSkipped, Required: true, Detail: skipDetail},
	}
}
