package governance

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// CycloneDXComponent represents a single software dependency component in CycloneDX 1.6 JSON.
type CycloneDXComponent struct {
	Type    string `json:"type"`
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	PURL    string `json:"purl,omitempty"`
}

// CycloneDXSBOM is a minimal CycloneDX 1.6 JSON Software Bill of Materials.
type CycloneDXSBOM struct {
	BOMFormat    string                `json:"bomFormat"`
	SpecVersion  string                `json:"specVersion"`
	Version      int                   `json:"version"`
	Metadata     CycloneDXMetadata     `json:"metadata"`
	Components   []CycloneDXComponent  `json:"components"`
	Dependencies []CycloneDXDependency `json:"dependencies,omitempty"`
	Properties   []CycloneDXProperty   `json:"properties,omitempty"`
}

// CycloneDXMetadata records SBOM generation timestamp and root component.
type CycloneDXMetadata struct {
	Timestamp string             `json:"timestamp"`
	Component CycloneDXComponent `json:"component"`
}

// CycloneDXDependency maps a component reference.
type CycloneDXDependency struct {
	Ref string `json:"ref"`
}

// CycloneDXProperty records key/value metadata on the SBOM.
type CycloneDXProperty struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// ProvenanceSummary captures SLSA v1.2-aligned local build provenance metadata without
// making unsupported SLSA level certification claims.
type ProvenanceSummary struct {
	SpecVersion    string            `json:"specVersion"`
	BuilderID      string            `json:"builderId"`
	PolicyVersion  string            `json:"policyVersion"`
	ProjectID      string            `json:"projectId"`
	Revision       string            `json:"revision"`
	TreeDigest     string            `json:"treeDigest,omitempty"`
	ManifestDigest string            `json:"manifestDigest,omitempty"`
	ArtifactDigest string            `json:"artifactDigest,omitempty"`
	SBOMDigest     string            `json:"sbomDigest"`
	AssuranceClaim string            `json:"assuranceClaim"`
	Toolchains     map[string]string `json:"toolchains,omitempty"`
}

// BuildCycloneDXSBOM constructs a deterministic CycloneDX 1.6 JSON SBOM from manifest bytes
// (`go.mod`, `package.json`, `Cargo.toml`) and returns the encoded JSON and its SHA-256 hex digest.
func BuildCycloneDXSBOM(projectName string, manifests map[string][]byte) (CycloneDXSBOM, []byte, string, error) {
	if strings.TrimSpace(projectName) == "" {
		projectName = "workspace-project"
	}
	seen := map[string]CycloneDXComponent{}
	paths := make([]string, 0, len(manifests))
	for p := range manifests {
		paths = append(paths, p)
	}
	sort.Strings(paths)

	for _, rel := range paths {
		raw := manifests[rel]
		base := filepath.Base(rel)
		switch base {
		case "go.mod":
			parseGoModComponents(raw, seen)
		case "package.json":
			parsePackageJSONComponents(raw, seen)
		case "Cargo.toml":
			parseCargoTomlComponents(raw, seen)
		}
	}

	keys := make([]string, 0, len(seen))
	for k := range seen {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	components := make([]CycloneDXComponent, 0, len(keys))
	for _, k := range keys {
		components = append(components, seen[k])
	}

	sbom := CycloneDXSBOM{
		BOMFormat:   "CycloneDX",
		SpecVersion: "1.6",
		Version:     1,
		Metadata: CycloneDXMetadata{
			Timestamp: time.Unix(0, 0).UTC().Format(time.RFC3339),
			Component: CycloneDXComponent{
				Type: "application",
				Name: projectName,
			},
		},
		Components: components,
		Properties: []CycloneDXProperty{
			{Name: "mawam:policy_version", Value: PolicyVersion},
		},
	}
	encoded, err := json.MarshalIndent(sbom, "", "  ")
	if err != nil {
		return CycloneDXSBOM{}, nil, "", err
	}
	sum := sha256.Sum256(encoded)
	return sbom, encoded, hex.EncodeToString(sum[:]), nil
}

// BuildProvenanceSummary constructs an honest SLSA v1.2-aligned local provenance record.
func BuildProvenanceSummary(projectID, revision, treeDigest, manifestDigest, artifactDigest, sbomDigest string, toolchains map[string]string) ProvenanceSummary {
	return ProvenanceSummary{
		SpecVersion:    "https://slsa.dev/provenance/v1",
		BuilderID:      "https://github.com/Masih-Awam/Masih-Awam-Workspace/local-server-verifier",
		PolicyVersion:  PolicyVersion,
		ProjectID:      projectID,
		Revision:       revision,
		TreeDigest:     treeDigest,
		ManifestDigest: manifestDigest,
		ArtifactDigest: artifactDigest,
		SBOMDigest:     sbomDigest,
		AssuranceClaim: "local-server-verified-no-slsa-level-certification",
		Toolchains:     toolchains,
	}
}

func parseGoModComponents(raw []byte, out map[string]CycloneDXComponent) {
	sc := bufio.NewScanner(bytes.NewReader(raw))
	inBlock := false
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if idx := strings.Index(line, "//"); idx >= 0 {
			line = strings.TrimSpace(line[:idx])
		}
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "require (") || line == "require(" {
			inBlock = true
			continue
		}
		if inBlock && line == ")" {
			inBlock = false
			continue
		}
		if inBlock || strings.HasPrefix(line, "require ") {
			modLine := strings.TrimSpace(strings.TrimPrefix(line, "require "))
			fields := strings.Fields(modLine)
			if len(fields) >= 2 {
				name, ver := fields[0], fields[1]
				key := "golang:" + name + "@" + ver
				out[key] = CycloneDXComponent{
					Type:    "library",
					Name:    name,
					Version: ver,
					PURL:    "pkg:golang/" + name + "@" + ver,
				}
			}
		}
	}
}

func parsePackageJSONComponents(raw []byte, out map[string]CycloneDXComponent) {
	var pkg struct {
		Dependencies         map[string]string `json:"dependencies"`
		DevDependencies      map[string]string `json:"devDependencies"`
		OptionalDependencies map[string]string `json:"optionalDependencies"`
	}
	if json.Unmarshal(raw, &pkg) != nil {
		return
	}
	addMap := func(m map[string]string) {
		for name, ver := range m {
			if strings.TrimSpace(name) == "" {
				continue
			}
			key := "npm:" + name + "@" + ver
			out[key] = CycloneDXComponent{
				Type:    "library",
				Name:    name,
				Version: ver,
				PURL:    "pkg:npm/" + name + "@" + ver,
			}
		}
	}
	addMap(pkg.Dependencies)
	addMap(pkg.DevDependencies)
	addMap(pkg.OptionalDependencies)
}

func parseCargoTomlComponents(raw []byte, out map[string]CycloneDXComponent) {
	sc := bufio.NewScanner(bytes.NewReader(raw))
	inDeps := false
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if idx := strings.Index(line, "#"); idx >= 0 {
			line = strings.TrimSpace(line[:idx])
		}
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			sec := strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
			inDeps = sec == "dependencies" || sec == "dev-dependencies" || sec == "build-dependencies"
			continue
		}
		if !inDeps {
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok {
			name := strings.TrimSpace(k)
			ver := strings.Trim(strings.TrimSpace(v), `"'`)
			if name == "" {
				continue
			}
			if strings.HasPrefix(ver, "{") {
				ver = "declared"
			}
			key := "cargo:" + name + "@" + ver
			out[key] = CycloneDXComponent{
				Type:    "library",
				Name:    name,
				Version: ver,
				PURL:    "pkg:cargo/" + name + "@" + ver,
			}
		}
	}
}
