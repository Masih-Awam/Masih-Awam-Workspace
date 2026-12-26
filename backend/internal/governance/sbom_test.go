package governance

import (
	"strings"
	"testing"
)

func TestBuildCycloneDXSBOMAndProvenance(t *testing.T) {
	manifests := map[string][]byte{
		"go.mod": []byte("module example.com/app\n\ngo 1.27\n\nrequire (\n\tgithub.com/google/uuid v1.6.0\n)\n"),
		"web/package.json": []byte(`{
			"dependencies": {"react": "^19.0.0"},
			"devDependencies": {"vitest": "^4.0.0"}
		}`),
		"rust/Cargo.toml": []byte("[package]\nname = \"demo\"\n\n[dependencies]\nserde = \"1.0.200\"\n"),
	}

	sbom, encoded, digest, err := BuildCycloneDXSBOM("demo-app", manifests)
	if err != nil {
		t.Fatalf("BuildCycloneDXSBOM: %v", err)
	}
	if sbom.BOMFormat != "CycloneDX" || sbom.SpecVersion != "1.6" {
		t.Fatalf("unexpected SBOM header: %+v", sbom)
	}
	if len(sbom.Components) != 4 {
		t.Fatalf("expected 4 components, got %d: %+v", len(sbom.Components), sbom.Components)
	}
	if len(digest) != 64 || !strings.Contains(string(encoded), "pkg:golang/github.com/google/uuid@v1.6.0") {
		t.Fatalf("unexpected SBOM output: digest=%s", digest)
	}

	prov := BuildProvenanceSummary("proj-1", "r3", "tree-abc", "man-def", "art-ghi", digest, map[string]string{"go": "sha-go"})
	if prov.PolicyVersion != PolicyVersion || prov.AssuranceClaim != "local-server-verified-no-slsa-level-certification" {
		t.Fatalf("unexpected provenance: %+v", prov)
	}

	sum := Summary()
	if sum.PolicyVersion != PolicyVersion || sum.MaxFileLines != 800 || len(sum.Standards) < 10 {
		t.Fatalf("unexpected policy summary: %+v", sum)
	}
}
