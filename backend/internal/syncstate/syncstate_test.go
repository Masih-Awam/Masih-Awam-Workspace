package syncstate

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSnapshotFingerprintsIndependentResources(t *testing.T) {
	dir := t.TempDir()
	project := "proj-sync"

	snapshot := Snapshot(dir, project)
	for _, resource := range Resources {
		if snapshot[resource] != "" {
			t.Fatalf("expected empty initial %s fingerprint, got %q", resource, snapshot[resource])
		}
	}
	if got := Snapshot("", project); len(got) != len(Resources) {
		t.Fatalf("unexpected snapshot without projects dir: %+v", got)
	}

	evidence := filepath.Join(dir, project, "dependency-data", "evidence", "ev-1.json")
	writeTestFile(t, evidence, `{"summary":{"id":"ev-1"}}`)
	afterEvidence := Snapshot(dir, project)
	if afterEvidence[ResourceDependencies] == "" || afterEvidence[ResourceDependencies] == snapshot[ResourceDependencies] {
		t.Fatalf("evidence write must change dependencies fingerprint: %+v", afterEvidence)
	}
	for _, resource := range []string{ResourceReports, ResourceHandoff, ResourceArtifacts} {
		if afterEvidence[resource] != snapshot[resource] {
			t.Fatalf("evidence write changed %s fingerprint", resource)
		}
	}
	if again := Fingerprint(dir, project, ResourceDependencies); again != afterEvidence[ResourceDependencies] {
		t.Fatalf("fingerprint must be stable when files are unchanged: %q vs %q", again, afterEvidence[ResourceDependencies])
	}

	// Temp files and non-JSON files do not perturb the fingerprint.
	writeTestFile(t, filepath.Join(dir, project, "dependency-data", "evidence", ".tmp-atomic"), "partial")
	writeTestFile(t, filepath.Join(dir, project, "dependency-data", "evidence", "note.txt"), "ignored")
	if got := Fingerprint(dir, project, ResourceDependencies); got != afterEvidence[ResourceDependencies] {
		t.Fatalf("temporary/non-JSON files changed fingerprint: %q vs %q", got, afterEvidence[ResourceDependencies])
	}

	writeTestFile(t, filepath.Join(dir, project, "dependency-data", "audits", "aud-1.json"), `{"id":"aud-1"}`)
	afterAudit := Fingerprint(dir, project, ResourceDependencies)
	if afterAudit == "" || afterAudit == afterEvidence[ResourceDependencies] {
		t.Fatalf("audit write must change dependencies fingerprint")
	}

	writeTestFile(t, filepath.Join(dir, project, "source", ".reports", "r1.json"), `{"id":"r1"}`)
	afterHighReports := Fingerprint(dir, project, ResourceReports)
	if afterHighReports == "" {
		t.Fatal("high-code report must populate reports fingerprint")
	}
	writeTestFile(t, filepath.Join(dir, project, ".reports", "r2.json"), `{"id":"r2"}`)
	afterLowReports := Fingerprint(dir, project, ResourceReports)
	if afterLowReports == afterHighReports {
		t.Fatal("low-code report must change reports fingerprint")
	}

	writeTestFile(t, filepath.Join(dir, project, "source", ".handoff.json"), `{"progress":"first"}`)
	handoff1 := Fingerprint(dir, project, ResourceHandoff)
	if handoff1 == "" {
		t.Fatal("handoff file must populate handoff fingerprint")
	}
	writeTestFile(t, filepath.Join(dir, project, "source", ".handoff.json"), `{"progress":"second-longer"}`)
	if handoff2 := Fingerprint(dir, project, ResourceHandoff); handoff2 == handoff1 || handoff2 == "" {
		t.Fatal("handoff rewrite must change fingerprint")
	}

	registry := filepath.Join(dir, ".execbroker", "artifacts", project, "registry.json")
	writeTestFile(t, registry, `{"schemaVersion":1,"artifacts":[]}`)
	artifacts1 := Fingerprint(dir, project, ResourceArtifacts)
	if artifacts1 == "" {
		t.Fatal("artifact registry must populate artifacts fingerprint")
	}
	writeTestFile(t, registry, `{"schemaVersion":1,"artifacts":[{"id":"a1"}]}`)
	if artifacts2 := Fingerprint(dir, project, ResourceArtifacts); artifacts2 == artifacts1 || artifacts2 == "" {
		t.Fatal("artifact registry rewrite must change fingerprint")
	}

	// Another project must not affect this project's fingerprints.
	writeTestFile(t, filepath.Join(dir, "other", "source", ".handoff.json"), `{"progress":"other"}`)
	if got := Fingerprint(dir, project, ResourceHandoff); got == "" {
		t.Fatal("project fingerprint unexpectedly cleared")
	}
	if invalid := Fingerprint(dir, "../escape", ResourceDependencies); invalid != "" {
		t.Fatalf("invalid project id must not read outside root: %q", invalid)
	}
}
