// Package publish implements the shared, revision-bound 1-Click Publish pipeline
// for Studio REST and HTTP MCP, ensuring identical model preparation, fail-closed
// verification gates, accurate coverage, and crash-consistent artifact promotion.
package publish

import (
	"context"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

// ArtifactState represents the authoritative server-evaluated state of a publish run or artifact.
type ArtifactState string

// ProjectLockCoordinator executes fn under the project store's exclusive mutation locks
// for the primary project and all mutable project dependencies (imported DBs, design systems),
// ensuring full snapshot validation and artifact promotion cannot interleave with concurrent saves.
type ProjectLockCoordinator interface {
	WithProjectsCommitLock(ctx context.Context, projectIDs []string, fn func(locked map[string]*domain.Project) error) error
}

const (
	StateVerified              ArtifactState = "verified"
	StatePublishReady          ArtifactState = "publish_ready"
	StateFailed                ArtifactState = "failed"
	StateUnverified            ArtifactState = "unverified"
	StateStale                 ArtifactState = "stale"
	StateCodegenOnly           ArtifactState = "codegen_only"
	StateBlockedByValidation   ArtifactState = "blocked_by_validation"
	StateToolchainNotInstalled ArtifactState = "toolchain_not_installed"
	StateUnsupportedStack      ArtifactState = "unsupported_stack"
	StateInvalidModel          ArtifactState = "invalid_model"
	StateRedisRequired         ArtifactState = "redis_required"
	StateCodegenFailed         ArtifactState = "codegen_failed"
	StateDraft                 ArtifactState = "draft"
)

// CheckStatus represents the status of an individual verification gate.
type CheckStatus string

const (
	CheckPassed        CheckStatus = "passed"
	CheckFailed        CheckStatus = "failed"
	CheckSkipped       CheckStatus = "skipped"
	CheckUnavailable   CheckStatus = "unavailable"
	CheckNotApplicable CheckStatus = "not_applicable"
)

// CheckResult reports a machine-readable verification gate outcome.
type CheckResult struct {
	ID       string      `json:"id"`
	Name     string      `json:"name"`
	Status   CheckStatus `json:"status"`
	Required bool        `json:"required"`
	Detail   string      `json:"detail,omitempty"`
}

// Snapshot captures an immutable model + dependency snapshot before validation and codegen.
type Snapshot struct {
	ProjectID         string            `json:"projectId"`
	ProjectVersion    int64             `json:"projectVersion,omitempty"`
	ModelDigest       string            `json:"modelDigest"`
	DependencyDigests map[string]string `json:"dependencyDigests,omitempty"`
	SnapshotDigest    string            `json:"snapshotDigest"`
	Kind              string            `json:"kind"`
	Stack             string            `json:"stack"`
	Framework         string            `json:"framework"`
	CapturedAt        time.Time         `json:"capturedAt"`
}

// ExactCoverageEvidence records exact covered/total counts for low-code verification.
type ExactCoverageEvidence struct {
	TargetsCovered  int    `json:"targets_covered"`
	TargetsTotal    int    `json:"targets_total"`
	NodesCovered    int    `json:"nodes_covered"`
	NodesTotal      int    `json:"nodes_total"`
	BranchesCovered int    `json:"branches_covered"`
	BranchesTotal   int    `json:"branches_total"`
	Status          string `json:"status"`
}

// VerificationReceipt is the unified v2 revision-bound verification wire contract shared across Go and TypeScript.
type VerificationReceipt struct {
	SchemaVersion           int                    `json:"schema_version"`
	PolicyVersion           string                 `json:"policy_version,omitempty"`
	SBOMDigest              string                 `json:"sbom_digest,omitempty"`
	AccountID               string                 `json:"account_id"`
	ProjectID               string                 `json:"project_id"`
	ContractRevision        int                    `json:"contract_revision"`
	ContractDigest          string                 `json:"contract_digest"`
	BaseRevision            string                 `json:"base_revision"`
	AppliedRevision         string                 `json:"applied_revision"`
	CandidateDigest         string                 `json:"candidate_digest"`
	GenerationRunID         string                 `json:"generation_run_id"`
	RunID                   string                 `json:"run_id"`
	IssuedAt                string                 `json:"issued_at"`
	Status                  string                 `json:"status"`
	Applied                 bool                   `json:"applied"`
	SnapshotDigest          string                 `json:"snapshot_digest,omitempty"`
	ArtifactDigest          string                 `json:"artifact_digest,omitempty"`
	RequirementResults      map[string]string      `json:"requirement_results"`
	CompilerDiagnostics     []string               `json:"compiler_diagnostics"`
	CompilerWarnings        int                    `json:"compiler_warnings"`
	TestsPassed             bool                   `json:"tests_passed"`
	CoveragePercent         float64                `json:"coverage_percent"`
	ExactCoverage           *ExactCoverageEvidence `json:"exact_coverage,omitempty"`
	MeaningfulAssertions    int                    `json:"meaningful_assertions"`
	UnavailableCapabilities []string               `json:"unavailable_capabilities,omitempty"`
	BrowserVerified         bool                   `json:"browser_verified"`
	BrowserErrors           []string               `json:"browser_errors"`
	Viewports               []string               `json:"viewports"`
	ToolchainAvailable      bool                   `json:"toolchain_available"`
}

// Artifact is the unified response and persisted metadata for a publish run.
type Artifact struct {
	OK                  bool                   `json:"ok"`
	Generated           bool                   `json:"generated"`
	Verified            bool                   `json:"verified"`
	PublishReady        bool                   `json:"publishReady"`
	Stale               bool                   `json:"stale,omitempty"`
	VerificationStatus  string                 `json:"verificationStatus"`
	ArtifactState       ArtifactState          `json:"artifactState,omitempty"`
	GenerationID        string                 `json:"generationId,omitempty"`
	ArtifactDigest      string                 `json:"artifactDigest,omitempty"`
	Snapshot            *Snapshot              `json:"snapshot,omitempty"`
	Stack               string                 `json:"stack"`
	Framework           string                 `json:"framework"`
	Steps               []toolchain.VerifyStep `json:"steps"`
	Checks              []CheckResult          `json:"checks,omitempty"`
	Files               []toolchain.File       `json:"files"`
	Sync                *codegen.SyncReport    `json:"sync,omitempty"`
	HasZip              bool                   `json:"hasZip"`
	GeneratedAt         time.Time              `json:"generatedAt"`
	Message             string                 `json:"message,omitempty"`
	CoveragePercent     float64                `json:"coveragePercent,omitempty"`
	CoverageWarning     string                 `json:"coverageWarning,omitempty"`
	BrowserErrors       []string               `json:"browserErrors,omitempty"`
	Diagnostics         []studio.Diagnostic    `json:"diagnostics,omitempty"`
	MissingAssets       []string               `json:"missingAssets,omitempty"`
	VerificationReceipt *VerificationReceipt   `json:"verification_receipt,omitempty"`
}

// BindRequest carries optional client-supplied correlation/expected revision fields.
type BindRequest struct {
	ContractRevision int      `json:"contract_revision"`
	ContractDigest   string   `json:"contract_digest"`
	BaseRevision     string   `json:"base_revision"`
	CandidateDigest  string   `json:"candidate_digest"`
	GenerationRunID  string   `json:"generation_run_id"`
	RequirementIDs   []string `json:"requirement_ids"`
	ExpectedRevision string   `json:"expected_revision,omitempty"`
	ExpectedDigest   string   `json:"expected_digest,omitempty"`
}

// Request configures a single publish invocation from Studio REST or HTTP MCP.
type Request struct {
	ProjectID string
	AccountID string
	Trigger   string // "studio" | "mcp"
	Bind      BindRequest
}

// ProjectStore provides read access to persisted projects.
type ProjectStore interface {
	ProjectByID(ctx context.Context, id string) (*domain.Project, error)
}

// MigrationStore provides read access to applied migration journals.
type MigrationStore interface {
	ListMigrations(ctx context.Context, projectID string) ([]domain.MigrationJournal, error)
}

// Sandbox provides toolchain verification in an isolated environment.
type Sandbox interface {
	VerifyToolchain(ctx context.Context, stack string, files []toolchain.File, routes []string) (toolchain.VerifyResult, error)
}

// Dependencies wires external stores and sandbox capabilities into Service.
type Dependencies struct {
	Projects       ProjectStore
	Migrations     MigrationStore
	Sandbox        Sandbox
	ProjectsDir    string
	AssetsDir      func(projectID string) string
	ProjectVersion func(ctx context.Context, projectID string) int64
}

// RuntimeEnvSnapshot holds server-private and public runtime env vars bound to a verified artifact generation.
type RuntimeEnvSnapshot struct {
	AllEnv    map[string]string `json:"allEnv"`
	PublicEnv map[string]string `json:"publicEnv"`
}
