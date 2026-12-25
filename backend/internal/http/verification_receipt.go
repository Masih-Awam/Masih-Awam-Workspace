package httpapi

import "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/publish"

// ExactCoverageEvidence records exact covered/total counts for low-code verification.
type ExactCoverageEvidence = publish.ExactCoverageEvidence

// VerificationReceipt is the unified v2 revision-bound verification wire contract shared across Go and TypeScript.
type VerificationReceipt = publish.VerificationReceipt

// ServerReceiptInput holds authoritative server-side verification results (never untrusted client claims).
type ServerReceiptInput = publish.ServerReceiptInput

// BuildServerVerifiedReceipt constructs a v2 VerificationReceipt exclusively from
// server-owned execution results (never from untrusted client-supplied verification claims).
func BuildServerVerifiedReceipt(in ServerReceiptInput) VerificationReceipt {
	return publish.BuildServerVerifiedReceipt(in)
}
