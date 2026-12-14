package domain

import "time"

// Candidate lifecycle states. A candidate is never "applied" here: committing a candidate to the project
// deletes it, so a row only ever represents work that is NOT part of the saved project.
const (
	CandidateRejected = "rejected" // failed validation/verification; retained for an explicit authorized fix
	CandidateStaged   = "staged"   // validated but not yet durably committed (e.g. awaiting security approval)
)

const (
	// MaxCandidatePayloadBytes bounds one retained candidate.
	MaxCandidatePayloadBytes = 2 << 20
	// MaxCandidateDiagnosticsBytes bounds the stored diagnostics of one candidate.
	MaxCandidateDiagnosticsBytes = 64 << 10
	// MaxCandidatesPerProject bounds how many candidates one account keeps per project.
	MaxCandidatesPerProject = 5
	// CandidateTTL is how long an unresolved candidate is retained.
	CandidateTTL = 14 * 24 * time.Hour
)

// AssistantCandidate durably retains the exact generated model that did not become part of a saved project,
// bound to the project revision it was staged against, so it survives reload and restart.
type AssistantCandidate struct {
	ID          string `gorm:"primaryKey;size:64"`
	AccountID   string `gorm:"index:idx_candidate_scope,priority:1;index:idx_candidate_digest,unique,priority:1;size:64;not null"`
	ProjectID   string `gorm:"index:idx_candidate_scope,priority:2;index:idx_candidate_digest,unique,priority:2;size:64;not null"`
	OperationID string `gorm:"size:64"`
	// Identity of the work the candidate belongs to, so it is only ever merged into that same work.
	ConversationID   string `gorm:"size:64"`
	ApprovalRevision int
	ContractDigest   string `gorm:"size:64"`
	CatalogVersion   string `gorm:"size:32"`
	TaskID           string `gorm:"size:64"`
	BaseRevision     string `gorm:"size:64;not null"`
	// Digest is the SHA-256 of Payload, computed by the server; (account, project, digest) is idempotent.
	Digest      string `gorm:"size:64;not null;index:idx_candidate_digest,unique,priority:3"`
	Status      string `gorm:"size:16;not null"`
	Payload     string `gorm:"type:text;not null"`
	Diagnostics string `gorm:"type:text"`
	TraceID     string `gorm:"size:32"`
	CreatedAt   time.Time
	UpdatedAt   time.Time `gorm:"index"`
	ExpiresAt   time.Time `gorm:"index"`
}
