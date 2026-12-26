package governance

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	ErrMissingResolvedLockfile = errors.New("sbom_missing_resolved_lockfile")
	ErrInvalidSBOM             = errors.New("sbom_invalid")
)

// CycloneDXHash records a cryptographic hash for a resolved component.
type CycloneDXHash struct {
	Alg     string `json:"alg"`
	Content string `json:"content"`
}

// CycloneDXComponent represents a single resolved software component in CycloneDX 1.6 JSON.
type CycloneDXComponent struct {
	BOMRef  string          `json:"bom-ref"`
	Type    string          `json:"type"`
	Name    string          `json:"name"`
	Version string          `json:"version"`
	PURL    string          `json:"purl"`
	Hashes  []CycloneDXHash `json:"hashes,omitempty"`
}

// CycloneDXSBOM is a validated CycloneDX 1.6 JSON Software Bill of Materials.
type CycloneDXSBOM struct {
	BOMFormat    string                `json:"bomFormat"`
	SpecVersion  string                `json:"specVersion"`
	SerialNumber string                `json:"serialNumber"`
	Version      int                   `json:"version"`
	Metadata     CycloneDXMetadata     `json:"metadata"`
	Components   []CycloneDXComponent  `json:"components"`
	Dependencies []CycloneDXDependency `json:"dependencies"`
	Properties   []CycloneDXProperty   `json:"properties,omitempty"`
}

// CycloneDXMetadata records SBOM generation timestamp and root component.
type CycloneDXMetadata struct {
	Timestamp string            `json:"timestamp"`
	Component CycloneDXRootComp `json:"component"`
}

// CycloneDXRootComp represents the root application component.
type CycloneDXRootComp struct {
	BOMRef string `json:"bom-ref"`
	Type   string `json:"type"`
	Name   string `json:"name"`
}

// CycloneDXDependency maps a component dependency graph edge.
type CycloneDXDependency struct {
	Ref       string   `json:"ref"`
	DependsOn []string `json:"dependsOn,omitempty"`
}

// CycloneDXProperty records key/value metadata on the SBOM.
type CycloneDXProperty struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// ProvenanceSubject binds an in-toto SLSA v1.2 statement to an exact output artifact digest.
type ProvenanceSubject struct {
	Name   string            `json:"name"`
	Digest map[string]string `json:"digest"`
}

// ProvenanceSummary captures an SLSA v1.2 in-toto aligned local build provenance record
// without making unsupported SLSA level certification claims.
type ProvenanceSummary struct {
	Type           string              `json:"_type"`
	PredicateType  string              `json:"predicateType"`
	Subject        []ProvenanceSubject `json:"subject"`
	BuilderID      string              `json:"builderId"`
	PolicyVersion  string              `json:"policyVersion"`
	ProjectID      string              `json:"projectId"`
	Revision       string              `json:"revision"`
	TreeDigest     string              `json:"treeDigest,omitempty"`
	ManifestDigest string              `json:"manifestDigest,omitempty"`
	ArtifactDigest string              `json:"artifactDigest,omitempty"`
	SBOMDigest     string              `json:"sbomDigest"`
	AssuranceClaim string              `json:"assuranceClaim"`
	Toolchains     map[string]string   `json:"toolchains,omitempty"`
}

// BuildCycloneDXSBOM constructs and validates a deterministic CycloneDX 1.6 JSON SBOM
// from resolved lockfiles (`go.sum`, `package-lock.json`, `Cargo.lock`). If a manifest
// declares external dependencies without a valid resolved lockfile, it fails closed.
func BuildCycloneDXSBOM(projectName string, files map[string][]byte) (CycloneDXSBOM, []byte, string, error) {
	if strings.TrimSpace(projectName) == "" {
		projectName = "workspace-project"
	}
	byDir := map[string]map[string][]byte{}
	for rel, raw := range files {
		slash := filepath.ToSlash(rel)
		dir := filepath.ToSlash(filepath.Dir(slash))
		base := filepath.Base(slash)
		if byDir[dir] == nil {
			byDir[dir] = map[string][]byte{}
		}
		byDir[dir][base] = raw
	}

	dirs := make([]string, 0, len(byDir))
	for d := range byDir {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)

	seen := map[string]CycloneDXComponent{}
	for _, dir := range dirs {
		m := byDir[dir]
		if goMod, ok := m["go.mod"]; ok {
			if hasGoExternalReqs(goMod) {
				goSum, hasSum := m["go.sum"]
				if !hasSum || len(bytes.TrimSpace(goSum)) == 0 {
					return CycloneDXSBOM{}, nil, "", fmt.Errorf("%w: go.sum required for resolved Go dependencies in %s", ErrMissingResolvedLockfile, dir)
				}
				if err := parseGoSumComponents(goSum, seen); err != nil {
					return CycloneDXSBOM{}, nil, "", err
				}
			}
		}
		if pkgJSON, ok := m["package.json"]; ok {
			if hasNodeExternalDeps(pkgJSON) {
				lockRaw, hasLock := m["package-lock.json"]
				if !hasLock || len(bytes.TrimSpace(lockRaw)) == 0 {
					return CycloneDXSBOM{}, nil, "", fmt.Errorf("%w: package-lock.json required for resolved npm dependencies in %s", ErrMissingResolvedLockfile, dir)
				}
				if err := parsePackageLockComponents(lockRaw, seen); err != nil {
					return CycloneDXSBOM{}, nil, "", err
				}
			}
		}
		if cargoToml, ok := m["Cargo.toml"]; ok {
			if hasCargoExternalDeps(cargoToml) {
				cargoLock, hasLock := m["Cargo.lock"]
				if !hasLock || len(bytes.TrimSpace(cargoLock)) == 0 {
					return CycloneDXSBOM{}, nil, "", fmt.Errorf("%w: Cargo.lock required for resolved Cargo dependencies in %s", ErrMissingResolvedLockfile, dir)
				}
				if err := parseCargoLockComponents(cargoLock, seen); err != nil {
					return CycloneDXSBOM{}, nil, "", err
				}
			}
		}
	}

	keys := make([]string, 0, len(seen))
	for k := range seen {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	components := make([]CycloneDXComponent, 0, len(keys))
	rootDependsOn := make([]string, 0, len(keys))
	deps := make([]CycloneDXDependency, 0, len(keys)+1)
	for _, k := range keys {
		comp := seen[k]
		components = append(components, comp)
		rootDependsOn = append(rootDependsOn, comp.BOMRef)
		deps = append(deps, CycloneDXDependency{Ref: comp.BOMRef})
	}
	rootRef := "app:" + projectName
	deps = append([]CycloneDXDependency{{Ref: rootRef, DependsOn: rootDependsOn}}, deps...)

	serialID := uuid.NewSHA1(uuid.NameSpaceURL, []byte(projectName+"|"+strings.Join(keys, ",")))
	sbom := CycloneDXSBOM{
		BOMFormat:    "CycloneDX",
		SpecVersion:  "1.6",
		SerialNumber: "urn:uuid:" + serialID.String(),
		Version:      1,
		Metadata: CycloneDXMetadata{
			Timestamp: time.Unix(0, 0).UTC().Format(time.RFC3339),
			Component: CycloneDXRootComp{
				BOMRef: rootRef,
				Type:   "application",
				Name:   projectName,
			},
		},
		Components:   components,
		Dependencies: deps,
		Properties: []CycloneDXProperty{
			{Name: "mawam:policy_version", Value: PolicyVersion},
			{Name: "mawam:inventory_source", Value: "resolved-lockfiles"},
		},
	}
	if err := ValidateCycloneDXSBOM(sbom); err != nil {
		return CycloneDXSBOM{}, nil, "", err
	}
	encoded, err := json.MarshalIndent(sbom, "", "  ")
	if err != nil {
		return CycloneDXSBOM{}, nil, "", err
	}
	sum := sha256.Sum256(encoded)
	return sbom, encoded, hex.EncodeToString(sum[:]), nil
}

// ValidateCycloneDXSBOM verifies CycloneDX 1.6 structural invariants and rejects unresolved semver ranges.
func ValidateCycloneDXSBOM(sbom CycloneDXSBOM) error {
	if sbom.BOMFormat != "CycloneDX" || sbom.SpecVersion != "1.6" {
		return fmt.Errorf("%w: bomFormat/specVersion must be CycloneDX 1.6", ErrInvalidSBOM)
	}
	if !strings.HasPrefix(sbom.SerialNumber, "urn:uuid:") || sbom.Version < 1 {
		return fmt.Errorf("%w: invalid serialNumber or version", ErrInvalidSBOM)
	}
	if strings.TrimSpace(sbom.Metadata.Component.Name) == "" || strings.TrimSpace(sbom.Metadata.Component.BOMRef) == "" {
		return fmt.Errorf("%w: metadata.component.name and bom-ref are required", ErrInvalidSBOM)
	}
	refs := map[string]bool{sbom.Metadata.Component.BOMRef: true}
	for _, c := range sbom.Components {
		if strings.TrimSpace(c.BOMRef) == "" || strings.TrimSpace(c.Name) == "" || strings.TrimSpace(c.Version) == "" || !strings.HasPrefix(c.PURL, "pkg:") {
			return fmt.Errorf("%w: component %q missing bom-ref, version, or purl", ErrInvalidSBOM, c.Name)
		}
		if strings.ContainsAny(c.Version, "^~*><=") {
			return fmt.Errorf("%w: unresolved version range %q on component %q", ErrInvalidSBOM, c.Version, c.Name)
		}
		if refs[c.BOMRef] {
			return fmt.Errorf("%w: duplicate bom-ref %q", ErrInvalidSBOM, c.BOMRef)
		}
		refs[c.BOMRef] = true
	}
	for _, d := range sbom.Dependencies {
		if !refs[d.Ref] {
			return fmt.Errorf("%w: dependency ref %q not found in components", ErrInvalidSBOM, d.Ref)
		}
		for _, target := range d.DependsOn {
			if !refs[target] {
				return fmt.Errorf("%w: dependsOn ref %q not found in components", ErrInvalidSBOM, target)
			}
		}
	}
	return nil
}

// BuildProvenanceSummary constructs an honest SLSA v1.2 in-toto aligned local provenance record.
func BuildProvenanceSummary(projectID, revision, treeDigest, manifestDigest, artifactDigest, sbomDigest string, toolchains map[string]string) ProvenanceSummary {
	var subjects []ProvenanceSubject
	if artifactDigest != "" {
		subjects = append(subjects, ProvenanceSubject{
			Name:   projectID + "-" + revision,
			Digest: map[string]string{"sha256": artifactDigest},
		})
	}
	return ProvenanceSummary{
		Type:           "https://in-toto.io/Statement/v1",
		PredicateType:  "https://slsa.dev/provenance/v1",
		Subject:        subjects,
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

func hasGoExternalReqs(raw []byte) bool {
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
			if fields := strings.Fields(strings.TrimPrefix(line, "require ")); len(fields) >= 2 {
				return true
			}
		}
	}
	return false
}

func hasNodeExternalDeps(raw []byte) bool {
	var pkg struct {
		Dependencies         map[string]string `json:"dependencies"`
		DevDependencies      map[string]string `json:"devDependencies"`
		OptionalDependencies map[string]string `json:"optionalDependencies"`
	}
	if json.Unmarshal(raw, &pkg) != nil {
		return false
	}
	return len(pkg.Dependencies)+len(pkg.DevDependencies)+len(pkg.OptionalDependencies) > 0
}

func hasCargoExternalDeps(raw []byte) bool {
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
		if inDeps && strings.Contains(line, "=") {
			return true
		}
	}
	return false
}

func parseGoSumComponents(raw []byte, out map[string]CycloneDXComponent) error {
	sc := bufio.NewScanner(bytes.NewReader(raw))
	found := false
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) != 3 {
			continue
		}
		mod := fields[0]
		ver := strings.TrimSuffix(fields[1], "/go.mod")
		hashStr := fields[2]
		if mod == "" || ver == "" {
			continue
		}
		found = true
		purl := "pkg:golang/" + mod + "@" + ver
		comp := out[purl]
		if comp.BOMRef == "" {
			comp = CycloneDXComponent{
				BOMRef:  purl,
				Type:    "library",
				Name:    mod,
				Version: ver,
				PURL:    purl,
			}
		}
		if strings.HasPrefix(hashStr, "h1:") && !strings.HasSuffix(fields[1], "/go.mod") {
			comp.Hashes = []CycloneDXHash{{Alg: "SHA-256", Content: strings.TrimPrefix(hashStr, "h1:")}}
		}
		out[purl] = comp
	}
	if !found {
		return fmt.Errorf("%w: go.sum contains no resolved module checksums", ErrInvalidSBOM)
	}
	return nil
}

func parsePackageLockComponents(raw []byte, out map[string]CycloneDXComponent) error {
	var lock struct {
		LockfileVersion int `json:"lockfileVersion"`
		Packages        map[string]struct {
			Version   string `json:"version"`
			Integrity string `json:"integrity"`
		} `json:"packages"`
		Dependencies map[string]lockV1Dep `json:"dependencies"`
	}
	if err := json.Unmarshal(raw, &lock); err != nil {
		return fmt.Errorf("%w: invalid package-lock.json: %v", ErrInvalidSBOM, err)
	}
	count := 0
	for pkgPath, meta := range lock.Packages {
		if pkgPath == "" || meta.Version == "" {
			continue
		}
		name := pkgPath
		if idx := strings.LastIndex(pkgPath, "node_modules/"); idx >= 0 {
			name = pkgPath[idx+len("node_modules/"):]
		}
		if name == "" {
			continue
		}
		purl := "pkg:npm/" + name + "@" + meta.Version
		var hashes []CycloneDXHash
		if alg, digest, ok := strings.Cut(meta.Integrity, "-"); ok && digest != "" {
			hashes = []CycloneDXHash{{Alg: strings.ToUpper(alg), Content: digest}}
		}
		out[purl] = CycloneDXComponent{
			BOMRef:  purl,
			Type:    "library",
			Name:    name,
			Version: meta.Version,
			PURL:    purl,
			Hashes:  hashes,
		}
		count++
	}
	if count == 0 && len(lock.Dependencies) > 0 {
		count += collectLockV1Deps(lock.Dependencies, out)
	}
	if count == 0 {
		return fmt.Errorf("%w: package-lock.json contains no resolved packages", ErrInvalidSBOM)
	}
	return nil
}

type lockV1Dep struct {
	Version      string               `json:"version"`
	Integrity    string               `json:"integrity"`
	Dependencies map[string]lockV1Dep `json:"dependencies"`
}

func collectLockV1Deps(deps map[string]lockV1Dep, out map[string]CycloneDXComponent) int {
	n := 0
	for name, dep := range deps {
		if dep.Version != "" {
			purl := "pkg:npm/" + name + "@" + dep.Version
			var hashes []CycloneDXHash
			if alg, digest, ok := strings.Cut(dep.Integrity, "-"); ok && digest != "" {
				hashes = []CycloneDXHash{{Alg: strings.ToUpper(alg), Content: digest}}
			}
			out[purl] = CycloneDXComponent{
				BOMRef:  purl,
				Type:    "library",
				Name:    name,
				Version: dep.Version,
				PURL:    purl,
				Hashes:  hashes,
			}
			n++
		}
		if len(dep.Dependencies) > 0 {
			n += collectLockV1Deps(dep.Dependencies, out)
		}
	}
	return n
}

func parseCargoLockComponents(raw []byte, out map[string]CycloneDXComponent) error {
	sc := bufio.NewScanner(bytes.NewReader(raw))
	var curName, curVer, curSum string
	count := 0
	flush := func() {
		if curName != "" && curVer != "" {
			purl := "pkg:cargo/" + curName + "@" + curVer
			var hashes []CycloneDXHash
			if curSum != "" {
				hashes = []CycloneDXHash{{Alg: "SHA-256", Content: curSum}}
			}
			out[purl] = CycloneDXComponent{
				BOMRef:  purl,
				Type:    "library",
				Name:    curName,
				Version: curVer,
				PURL:    purl,
				Hashes:  hashes,
			}
			count++
		}
		curName, curVer, curSum = "", "", ""
	}
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "[[package]]" {
			flush()
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok {
			key := strings.TrimSpace(k)
			val := strings.Trim(strings.TrimSpace(v), `"'`)
			switch key {
			case "name":
				curName = val
			case "version":
				curVer = val
			case "checksum":
				curSum = val
			}
		}
	}
	flush()
	if count == 0 {
		return fmt.Errorf("%w: Cargo.lock contains no resolved packages", ErrInvalidSBOM)
	}
	return nil
}
