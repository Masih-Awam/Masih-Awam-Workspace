package governance

import (
	"errors"
	"strings"
	"testing"
)

func TestBuildCycloneDXSBOMResolvedLockfilesAndValidation(t *testing.T) {
	files := map[string][]byte{
		"go.mod":           []byte("module example.com/app\n\ngo 1.27\n\nrequire (\n\tgithub.com/google/uuid v1.6.0\n)\n"),
		"go.sum":           []byte("github.com/google/uuid v1.6.0 h1:NIvaJDMOsjHA8n1jAhLSgzrAzy1Hgr+hNrb57e+94F0=\ngithub.com/google/uuid v1.6.0/go.mod h1:TIyPZe4MgqvfeYDBFedMoGGpEw/LqOeaOT+nhxU+yHo=\n"),
		"web/package.json": []byte(`{"dependencies": {"react": "^19.0.0"}}`),
		"web/package-lock.json": []byte(`{
			"lockfileVersion": 3,
			"packages": {
				"": {"name": "web", "version": "1.0.0"},
				"node_modules/react": {"version": "19.1.0", "integrity": "sha512-abc123==", "dependencies": {"scheduler": "^0.26.0"}},
				"node_modules/scheduler": {"version": "0.26.0", "integrity": "sha512-def456=="}
			}
		}`),
		"rust/Cargo.toml": []byte("[package]\nname = \"demo\"\n\n[dependencies]\nserde = \"1.0\"\n"),
		"rust/Cargo.lock": []byte("[[package]]\nname = \"serde\"\nversion = \"1.0.215\"\nchecksum = \"deadbeef\"\ndependencies = [\n \"serde_derive\",\n]\n\n[[package]]\nname = \"serde_derive\"\nversion = \"1.0.215\"\nchecksum = \"cafebabe\"\n"),
	}

	sbom, encoded, digest, err := BuildCycloneDXSBOM("demo-app", files)
	if err != nil {
		t.Fatalf("BuildCycloneDXSBOM: %v", err)
	}
	if sbom.BOMFormat != "CycloneDX" || sbom.SpecVersion != "1.6" || !strings.HasPrefix(sbom.SerialNumber, "urn:uuid:") {
		t.Fatalf("unexpected SBOM header: %+v", sbom)
	}
	if len(sbom.Components) != 5 {
		t.Fatalf("expected 5 resolved components (incl transitive serde_derive), got %d: %+v", len(sbom.Components), sbom.Components)
	}
	if len(digest) != 64 || !strings.Contains(string(encoded), "pkg:npm/scheduler@0.26.0") {
		t.Fatalf("missing transitive resolved npm component: %s", string(encoded))
	}
	foundTransitiveEdge := false
	foundCargoEdge := false
	for _, d := range sbom.Dependencies {
		if d.Ref == "pkg:npm/react@19.1.0" && len(d.DependsOn) == 1 && d.DependsOn[0] == "pkg:npm/scheduler@0.26.0" {
			foundTransitiveEdge = true
		}
		if d.Ref == "pkg:cargo/serde@1.0.215" && len(d.DependsOn) == 1 && d.DependsOn[0] == "pkg:cargo/serde_derive@1.0.215" {
			foundCargoEdge = true
		}
	}
	if !foundTransitiveEdge || !foundCargoEdge {
		t.Fatalf("expected resolved transitive dependency edges (npm=%v cargo=%v), got %+v", foundTransitiveEdge, foundCargoEdge, sbom.Dependencies)
	}

	// Negative: missing lockfile when external dependencies are declared MUST fail closed.
	for _, tc := range []struct {
		name  string
		files map[string][]byte
	}{
		{"missing_go_sum", map[string][]byte{"go.mod": files["go.mod"]}},
		{"missing_pkg_lock", map[string][]byte{"package.json": files["web/package.json"]}},
		{"missing_cargo_lock", map[string][]byte{"Cargo.toml": files["rust/Cargo.toml"]}},
	} {
		if _, _, _, err := BuildCycloneDXSBOM("bad", tc.files); !errors.Is(err, ErrMissingResolvedLockfile) {
			t.Fatalf("%s: expected ErrMissingResolvedLockfile, got %v", tc.name, err)
		}
	}

	// Negative: manifest/lockfile mismatch (declared dep missing from lockfile) MUST fail closed.
	if _, _, _, err := BuildCycloneDXSBOM("mismatch-go", map[string][]byte{
		"go.mod": []byte("module example.com/app\n\ngo 1.27\nrequire github.com/google/uuid v1.6.0\n"),
		"go.sum": []byte("github.com/other/pkg v1.0.0 h1:abc=\n"),
	}); !errors.Is(err, ErrLockfileManifestMismatch) {
		t.Fatalf("expected ErrLockfileManifestMismatch for Go, got %v", err)
	}
	if _, _, _, err := BuildCycloneDXSBOM("mismatch-npm", map[string][]byte{
		"package.json":      []byte(`{"dependencies":{"react":"^19.0.0","lodash":"^4.17.21"}}`),
		"package-lock.json": files["web/package-lock.json"],
	}); !errors.Is(err, ErrLockfileManifestMismatch) {
		t.Fatalf("expected ErrLockfileManifestMismatch for npm, got %v", err)
	}
	if _, _, _, err := BuildCycloneDXSBOM("mismatch-npm-major", map[string][]byte{
		"package.json":      []byte(`{"dependencies":{"react":"^18.0.0"}}`),
		"package-lock.json": files["web/package-lock.json"],
	}); !errors.Is(err, ErrLockfileManifestMismatch) {
		t.Fatalf("expected ErrLockfileManifestMismatch for npm major version mismatch, got %v", err)
	}
	if _, _, _, err := BuildCycloneDXSBOM("mismatch-cargo", map[string][]byte{
		"Cargo.toml": []byte("[dependencies]\ntokio = \"1\"\n"),
		"Cargo.lock": files["rust/Cargo.lock"],
	}); !errors.Is(err, ErrLockfileManifestMismatch) {
		t.Fatalf("expected ErrLockfileManifestMismatch for Cargo, got %v", err)
	}

	// Negative: unresolved semver range in SBOM fails ValidateCycloneDXSBOM.
	badSBOM := sbom
	badSBOM.Components = append([]CycloneDXComponent(nil), sbom.Components...)
	badSBOM.Components[0].Version = "^1.6.0"
	if err := ValidateCycloneDXSBOM(badSBOM); !errors.Is(err, ErrInvalidSBOM) {
		t.Fatalf("expected ErrInvalidSBOM for unresolved version range, got %v", err)
	}

	// Positive: stdlib-only Go/Node produces valid empty-component CycloneDX 1.6 SBOM.
	stdlibSBOM, _, _, err := BuildCycloneDXSBOM("stdlib-app", map[string][]byte{
		"go.mod":       []byte("module example.com/stdlib\n\ngo 1.27\n"),
		"package.json": []byte(`{"name":"stdlib-node","version":"1.0.0"}`),
	})
	if err != nil || len(stdlibSBOM.Components) != 0 {
		t.Fatalf("expected valid empty stdlib SBOM, got %+v err=%v", stdlibSBOM, err)
	}

	// Negative: BuildProvenanceSummary rejects missing artifactDigest or sbomDigest.
	if _, err := BuildProvenanceSummary("proj-1", "r3", "tree-abc", "man-def", "", digest, nil); !errors.Is(err, ErrInvalidSBOM) {
		t.Fatalf("expected ErrInvalidSBOM for empty artifactDigest, got %v", err)
	}
	prov, err := BuildProvenanceSummary("proj-1", "r3", "tree-abc", "man-def", "art-ghi", digest, map[string]string{"go": "sha-go"})
	if err != nil || prov.Type != "https://in-toto.io/Statement/v1" || prov.PredicateType != "https://slsa.dev/provenance/v1" || prov.AssuranceClaim != "unattested-local-metadata-only-not-slsa-verified" {
		t.Fatalf("unexpected provenance: %+v err=%v", prov, err)
	}
}
