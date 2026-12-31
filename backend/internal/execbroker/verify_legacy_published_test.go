package execbroker

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/governance"
)

func legacyUnkeyedDigest(rec SourceVerificationReceipt) string {
	copyRec := rec
	copyRec.ReceiptDigest = ""
	copyRec.Stale = false
	raw, _ := json.Marshal(copyRec)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func TestLegacyV012PublishedArtifactCompatibleWhileUnkeyedReceiptUntrusted(t *testing.T) {
	dir := t.TempDir()
	projectsDir := filepath.Join(dir, "workspace-projects")
	execRoot := filepath.Join(dir, ".execbroker")
	const projectID = "legacy-hc-published"
	legacyRec := SourceVerificationReceipt{
		SchemaVersion: 2, PolicyVersion: VerifyPolicyVersion, GovernancePolicyVersion: governance.PolicyVersion,
		ID: "ver-v012-legacy", ProjectID: projectID, Revision: 1, TreeDigest: "tree-digest-r1",
		ManifestDigest: "manifest-digest-r1", WorkloadKind: "node-cli", Profile: "node-cli-tests",
		Provenance: ProvenanceTrustedVerified, Status: "passed", PublishReady: true,
		RequiredCheckIDs: []string{"tests_coverage"},
		Checks:           []VerificationCheck{{ID: "tests_coverage", Name: "Tests", Status: "passed", Required: true}},
		IssuedBy:         "legacy-owner", IssuedAt: time.Date(2026, 12, 30, 8, 0, 0, 0, time.UTC),
	}
	legacyRec.ReceiptDigest = legacyUnkeyedDigest(legacyRec)
	receiptDir := filepath.Join(execRoot, "verify", projectID)
	if err := os.MkdirAll(receiptDir, 0o750); err != nil {
		t.Fatal(err)
	}
	recRaw, _ := json.MarshalIndent(legacyRec, "", "  ")
	if err := os.WriteFile(filepath.Join(receiptDir, legacyRec.ID+".json"), recRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	// Seed the v0.1.2 published generation layout (manifest.json, bundle.zip, verification-receipt.json, current.json).
	pubBase := filepath.Join(projectsDir, projectID, "published")
	genID := "20261230T080000.000000000Z-legacy"
	genDir := filepath.Join(pubBase, "generations", genID)
	if err := os.MkdirAll(genDir, 0o750); err != nil {
		t.Fatal(err)
	}
	legacyArtifact := PublishedSourceArtifact{
		GenerationID: genID, ProjectID: projectID, Revision: 1, TreeDigest: legacyRec.TreeDigest,
		ArtifactDigest: "legacy-bundle-digest", ReceiptID: legacyRec.ID, ReceiptDigest: legacyRec.ReceiptDigest,
		Provenance: ProvenanceTrustedVerified, PublishedBy: "legacy-owner",
		PublishedAt: time.Date(2026, 12, 30, 8, 5, 0, 0, time.UTC), FileCount: 2,
	}
	artRaw, _ := json.MarshalIndent(legacyArtifact, "", "  ")
	if err := os.WriteFile(filepath.Join(genDir, "manifest.json"), artRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(genDir, "verification-receipt.json"), recRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(genDir, "bundle.zip"), []byte("legacy-bundle-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pubBase, "current.json"), artRaw, 0o600); err != nil {
		t.Fatal(err)
	}

	vs := NewVerifyService(nil, projectsDir, execRoot, nil)
	cur, err := vs.CurrentPublished(projectID)
	if err != nil || cur == nil || cur.GenerationID != genID || cur.ArtifactDigest != "legacy-bundle-digest" {
		t.Fatalf("legacy published generation must remain readable after upgrade: cur=%+v err=%v", cur, err)
	}
	if bundle, err := os.ReadFile(filepath.Join(genDir, "bundle.zip")); err != nil || string(bundle) != "legacy-bundle-bytes" {
		t.Fatalf("legacy published bundle must remain readable: %q err=%v", bundle, err)
	}
	list, err := vs.ListReceipts(projectID)
	if err != nil || len(list) != 1 || list[0].ID != legacyRec.ID {
		t.Fatalf("legacy receipt should remain visible for audit history: %+v err=%v", list, err)
	}
	if list[0].PublishReady {
		t.Fatal("legacy unkeyed receipt must not be presented as publish-ready under HMAC policy")
	}
	if _, err := vs.Publish(context.Background(), projectID, "owner", legacyRec.ID); !errors.Is(err, ErrReceiptUntrusted) {
		t.Fatalf("legacy unkeyed receipt promoted over new trust policy: %v", err)
	}
	// Rejected promotion must not create a key, alter current publication, or remove legacy files.
	if _, keyErr := os.Stat(filepath.Join(execRoot, "verify", "receipt.key")); !errors.Is(keyErr, os.ErrNotExist) {
		t.Fatal("failed legacy promotion unexpectedly minted verification receipt key material")
	}
	cur, err = vs.CurrentPublished(projectID)
	if err != nil || cur == nil || cur.GenerationID != genID {
		t.Fatalf("legacy publication changed after rejected promotion: %+v err=%v", cur, err)
	}

	// New verification receipts use the persisted HMAC key and remain publish-ready.
	signed := legacyRec
	signed.ID = "ver-keyed-new"
	digest, err := vs.computeReceiptDigest(signed)
	if err != nil {
		t.Fatalf("compute keyed receipt digest: %v", err)
	}
	signed.ReceiptDigest = digest
	if err := vs.saveReceipt(projectID, signed); err != nil {
		t.Fatal(err)
	}
	reloaded := NewVerifyService(nil, projectsDir, execRoot, nil)
	list, err = reloaded.ListReceipts(projectID)
	if err != nil {
		t.Fatal(err)
	}
	var keyedReady, legacyReady bool
	for _, r := range list {
		if r.ID == signed.ID && r.PublishReady {
			keyedReady = true
		}
		if r.ID == legacyRec.ID && r.PublishReady {
			legacyReady = true
		}
	}
	if !keyedReady || legacyReady {
		t.Fatalf("trust classification wrong after restart: keyed=%v legacy=%v receipts=%+v", keyedReady, legacyReady, list)
	}
	if cur, err := reloaded.CurrentPublished(projectID); err != nil || cur == nil || cur.GenerationID != genID {
		t.Fatalf("legacy publication must remain untouched alongside new keyed receipt: %+v err=%v", cur, err)
	}
}
