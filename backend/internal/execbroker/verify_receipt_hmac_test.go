package execbroker

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/governance"
)

func TestVerificationReceiptHMACPersistsAndRejectsUnkeyedForge(t *testing.T) {
	dir := t.TempDir()
	execRoot := filepath.Join(dir, ".execbroker")
	vs := NewVerifyService(nil, dir, execRoot, nil)
	rec := SourceVerificationReceipt{
		ProjectID:               "p1",
		PolicyVersion:           VerifyPolicyVersion,
		GovernancePolicyVersion: governance.PolicyVersion,
		Provenance:              ProvenanceTrustedVerified,
		PublishReady:            true,
		Status:                  "passed",
		RequiredCheckIDs:        []string{"tests_coverage"},
		Checks:                  []VerificationCheck{{ID: "tests_coverage", Required: true, Status: "passed"}},
	}
	digest, err := vs.computeReceiptDigest(rec)
	if err != nil {
		t.Fatal(err)
	}
	rec.ReceiptDigest = digest

	reloaded := NewVerifyService(nil, dir, execRoot, nil)
	if err := reloaded.validateReceiptForPromotion("p1", rec); err != nil {
		t.Fatalf("expected persisted HMAC key to validate receipt after restart, got %v", err)
	}

	// Forge using the legacy unkeyed SHA-256 scheme; promotion must reject it.
	forged := rec
	forged.ReceiptDigest = ""
	forged.Stale = false
	raw, _ := json.Marshal(forged)
	sum := sha256.Sum256(raw)
	forged.ReceiptDigest = hex.EncodeToString(sum[:])
	if err := reloaded.validateReceiptForPromotion("p1", forged); err == nil {
		t.Fatal("accepted unkeyed SHA-256 forged receipt")
	}

	// Tampering any signed field invalidates the HMAC.
	tampered := rec
	tampered.Checks = append([]VerificationCheck(nil), rec.Checks...)
	tampered.Checks[0].Detail = "tampered"
	if err := reloaded.validateReceiptForPromotion("p1", tampered); err == nil {
		t.Fatal("accepted tampered receipt")
	}

	// A different service root uses a distinct key and rejects the original receipt.
	other := NewVerifyService(nil, dir, filepath.Join(dir, "other-exec"), nil)
	if err := other.validateReceiptForPromotion("p1", rec); err == nil {
		t.Fatal("receipt validated under an unrelated signing key")
	}
}
