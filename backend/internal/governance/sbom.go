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

	"github.com/Masterminds/semver/v3"
	"github.com/google/uuid"
)

var (
	ErrMissingResolvedLockfile  = errors.New("sbom_missing_resolved_lockfile")
	ErrLockfileManifestMismatch = errors.New("sbom_lockfile_manifest_mismatch")
	ErrInvalidSBOM              = errors.New("sbom_invalid")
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
	Schema       string                `json:"$schema,omitempty"`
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
	depEdges := map[string]map[string]bool{}
	for _, dir := range dirs {
		m := byDir[dir]
		if goMod, ok := m["go.mod"]; ok {
			if reqs := parseGoDirectReqs(goMod); len(reqs) > 0 {
				goSum, hasSum := m["go.sum"]
				if !hasSum || len(bytes.TrimSpace(goSum)) == 0 {
					return CycloneDXSBOM{}, nil, "", fmt.Errorf("%w: go.sum required for resolved Go dependencies in %s", ErrMissingResolvedLockfile, dir)
				}
				if err := parseGoSumComponents(goSum, reqs, seen); err != nil {
					return CycloneDXSBOM{}, nil, "", err
				}
			}
		}
		if pkgJSON, ok := m["package.json"]; ok {
			if direct := parseNodeDirectDeps(pkgJSON); len(direct) > 0 {
				lockRaw, hasLock := m["package-lock.json"]
				if !hasLock || len(bytes.TrimSpace(lockRaw)) == 0 {
					return CycloneDXSBOM{}, nil, "", fmt.Errorf("%w: package-lock.json required for resolved npm dependencies in %s", ErrMissingResolvedLockfile, dir)
				}
				if err := parsePackageLockComponents(lockRaw, direct, seen, depEdges); err != nil {
					return CycloneDXSBOM{}, nil, "", err
				}
			}
		}
		if cargoToml, ok := m["Cargo.toml"]; ok {
			if direct := parseCargoDirectDeps(cargoToml); len(direct) > 0 {
				cargoLock, hasLock := m["Cargo.lock"]
				if !hasLock || len(bytes.TrimSpace(cargoLock)) == 0 {
					return CycloneDXSBOM{}, nil, "", fmt.Errorf("%w: Cargo.lock required for resolved Cargo dependencies in %s", ErrMissingResolvedLockfile, dir)
				}
				if err := parseCargoLockComponents(cargoLock, direct, seen, depEdges); err != nil {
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
		var childRefs []string
		for target := range depEdges[comp.BOMRef] {
			if _, exists := seen[target]; exists {
				childRefs = append(childRefs, target)
			}
		}
		sort.Strings(childRefs)
		deps = append(deps, CycloneDXDependency{Ref: comp.BOMRef, DependsOn: childRefs})
	}
	rootRef := "app:" + projectName
	deps = append([]CycloneDXDependency{{Ref: rootRef, DependsOn: rootDependsOn}}, deps...)

	serialID := uuid.NewSHA1(uuid.NameSpaceURL, []byte(projectName+"|"+strings.Join(keys, ",")))
	sbom := CycloneDXSBOM{
		Schema:       "http://cyclonedx.org/schema/bom-1.6.schema.json",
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
			{Name: "mawam:validation_mode", Value: "structural-invariants-only-not-full-json-schema"},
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
// Note: this performs structural-invariant checks only, not full CycloneDX 1.6 JSON Schema validation.
func ValidateCycloneDXSBOM(sbom CycloneDXSBOM) error {
	if sbom.Schema != "" && sbom.Schema != "http://cyclonedx.org/schema/bom-1.6.schema.json" {
		return fmt.Errorf("%w: unexpected $schema %q", ErrInvalidSBOM, sbom.Schema)
	}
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

// BuildProvenanceSummary constructs an artifact-bound local provenance metadata record.
// It fails closed if artifactDigest or sbomDigest is missing, and never claims independent SLSA attestation.
func BuildProvenanceSummary(projectID, revision, treeDigest, manifestDigest, artifactDigest, sbomDigest string, toolchains map[string]string) (ProvenanceSummary, error) {
	if strings.TrimSpace(artifactDigest) == "" || strings.TrimSpace(sbomDigest) == "" {
		return ProvenanceSummary{}, fmt.Errorf("%w: artifactDigest and sbomDigest are required for provenance binding", ErrInvalidSBOM)
	}
	subjects := []ProvenanceSubject{{
		Name:   projectID + "-" + revision,
		Digest: map[string]string{"sha256": artifactDigest},
	}}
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
		AssuranceClaim: "unattested-local-metadata-only-not-slsa-verified",
		Toolchains:     toolchains,
	}, nil
}

func parseGoDirectReqs(raw []byte) map[string]string {
	reqs := map[string]string{}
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
				reqs[fields[0]] = fields[1]
			}
		}
	}
	return reqs
}

func parseNodeDirectDeps(raw []byte) map[string]string {
	var pkg struct {
		Dependencies         map[string]string `json:"dependencies"`
		DevDependencies      map[string]string `json:"devDependencies"`
		OptionalDependencies map[string]string `json:"optionalDependencies"`
	}
	if json.Unmarshal(raw, &pkg) != nil {
		return nil
	}
	direct := map[string]string{}
	for k, v := range pkg.Dependencies {
		direct[k] = strings.TrimSpace(v)
	}
	for k, v := range pkg.DevDependencies {
		direct[k] = strings.TrimSpace(v)
	}
	for k, v := range pkg.OptionalDependencies {
		direct[k] = strings.TrimSpace(v)
	}
	return direct
}

func parseCargoDirectDeps(raw []byte) map[string]string {
	direct := map[string]string{}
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
		if inDeps {
			if k, v, ok := strings.Cut(line, "="); ok && strings.TrimSpace(k) != "" {
				crate := strings.TrimSpace(k)
				val := strings.TrimSpace(v)
				constraint := "*"
				if strings.HasPrefix(val, `"`) || strings.HasPrefix(val, `'`) {
					constraint = strings.Trim(val, `"'`)
				} else if idx := strings.Index(val, "version"); idx >= 0 {
					rest := val[idx+len("version"):]
					if _, afterEq, okEq := strings.Cut(rest, "="); okEq {
						afterEq = strings.TrimSpace(afterEq)
						if q := strings.IndexAny(afterEq, `"'`); q == 0 {
							quote := afterEq[0:1]
							if end := strings.Index(afterEq[1:], quote); end >= 0 {
								constraint = afterEq[1 : 1+end]
							}
						}
					}
				}
				direct[crate] = constraint
			}
		}
	}
	return direct
}

func parseGoSumComponents(raw []byte, direct map[string]string, out map[string]CycloneDXComponent) error {
	sc := bufio.NewScanner(bytes.NewReader(raw))
	found := false
	matched := map[string]bool{}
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
		if reqVer, ok := direct[mod]; ok && reqVer == ver {
			matched[mod] = true
		}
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
	for mod, reqVer := range direct {
		if !matched[mod] {
			return fmt.Errorf("%w: go.mod module %s@%s missing from go.sum", ErrLockfileManifestMismatch, mod, reqVer)
		}
	}
	return nil
}

func parsePackageLockComponents(raw []byte, direct map[string]string, out map[string]CycloneDXComponent, depEdges map[string]map[string]bool) error {
	var lock struct {
		LockfileVersion int `json:"lockfileVersion"`
		Packages        map[string]struct {
			Version      string            `json:"version"`
			Integrity    string            `json:"integrity"`
			Dependencies map[string]string `json:"dependencies"`
		} `json:"packages"`
		Dependencies map[string]lockV1Dep `json:"dependencies"`
	}
	if err := json.Unmarshal(raw, &lock); err != nil {
		return fmt.Errorf("%w: invalid package-lock.json: %v", ErrInvalidSBOM, err)
	}
	if lock.LockfileVersion < 1 || lock.LockfileVersion > 3 {
		return fmt.Errorf("%w: unsupported package-lock.json lockfileVersion %d", ErrInvalidSBOM, lock.LockfileVersion)
	}
	count := 0
	byPathPURL := map[string]string{}
	byPathVer := map[string]string{}
	byNamePURL := map[string]string{}
	byNameVer := map[string]string{}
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
		byPathPURL[pkgPath] = purl
		byPathVer[pkgPath] = meta.Version
		byNamePURL[name] = purl
		byNameVer[name] = meta.Version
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
	for pkgPath, meta := range lock.Packages {
		if pkgPath == "" || meta.Version == "" || len(meta.Dependencies) == 0 {
			continue
		}
		parentPURL := byPathPURL[pkgPath]
		if parentPURL == "" {
			continue
		}
		if depEdges[parentPURL] == nil {
			depEdges[parentPURL] = map[string]bool{}
		}
		for depName, depRange := range meta.Dependencies {
			targetPath := resolveNodeModulePath(pkgPath, depName, byPathPURL)
			if targetPath == "" {
				continue
			}
			if !semverSatisfies(depRange, byPathVer[targetPath]) {
				return fmt.Errorf("%w: package-lock %q dependency %q (%s) incompatible with selected %s", ErrLockfileManifestMismatch, pkgPath, depName, depRange, byPathVer[targetPath])
			}
			depEdges[parentPURL][byPathPURL[targetPath]] = true
		}
	}
	if count == 0 && len(lock.Dependencies) > 0 {
		count += collectLockV1Deps(lock.Dependencies, out, byNamePURL, byNameVer)
	}
	if count == 0 {
		return fmt.Errorf("%w: package-lock.json contains no resolved packages", ErrInvalidSBOM)
	}
	for depName, declaredRange := range direct {
		resolvedVer, ok := byPathVer["node_modules/"+depName]
		if !ok {
			resolvedVer, ok = byNameVer[depName]
		}
		if !ok {
			return fmt.Errorf("%w: package.json dependency %q missing from package-lock.json", ErrLockfileManifestMismatch, depName)
		}
		if !semverSatisfies(declaredRange, resolvedVer) {
			return fmt.Errorf("%w: package.json %q (%s) incompatible with resolved %s", ErrLockfileManifestMismatch, depName, declaredRange, resolvedVer)
		}
	}
	return nil
}

func resolveNodeModulePath(fromPkgPath, depName string, byPathPURL map[string]string) string {
	cur := fromPkgPath
	for {
		candidate := "node_modules/" + depName
		if cur != "" {
			candidate = cur + "/node_modules/" + depName
		}
		if _, ok := byPathPURL[candidate]; ok {
			return candidate
		}
		if cur == "" {
			return ""
		}
		if idx := strings.LastIndex(cur, "/node_modules/"); idx >= 0 {
			cur = cur[:idx]
		} else {
			cur = ""
		}
	}
}

func semverSatisfies(declared, resolved string) bool {
	d := strings.TrimSpace(declared)
	if d == "" || d == "*" || d == "latest" ||
		strings.HasPrefix(d, "workspace:") || strings.HasPrefix(d, "file:") ||
		strings.HasPrefix(d, "link:") || strings.HasPrefix(d, "git+") ||
		strings.HasPrefix(d, "http://") || strings.HasPrefix(d, "https://") ||
		strings.HasPrefix(d, "npm:") {
		return true
	}
	c, err := semver.NewConstraint(d)
	if err != nil {
		return false
	}
	v, err := semver.NewVersion(strings.TrimSpace(resolved))
	if err != nil {
		return false
	}
	return c.Check(v)
}

type lockV1Dep struct {
	Version      string               `json:"version"`
	Integrity    string               `json:"integrity"`
	Dependencies map[string]lockV1Dep `json:"dependencies"`
}

func collectLockV1Deps(deps map[string]lockV1Dep, out map[string]CycloneDXComponent, byNamePURL, byNameVer map[string]string) int {
	n := 0
	for name, dep := range deps {
		if dep.Version != "" {
			purl := "pkg:npm/" + name + "@" + dep.Version
			byNamePURL[name] = purl
			byNameVer[name] = dep.Version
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
			n += collectLockV1Deps(dep.Dependencies, out, byNamePURL, byNameVer)
		}
	}
	return n
}

func parseCargoLockComponents(raw []byte, direct map[string]string, out map[string]CycloneDXComponent, depEdges map[string]map[string]bool) error {
	sc := bufio.NewScanner(bytes.NewReader(raw))
	var curName, curVer, curSum string
	var curDeps []string
	byNameAndVer := map[string]map[string]string{}
	edgesByPURL := map[string][]string{}
	count := 0
	inDepsArray := false
	flush := func() {
		if curName != "" && curVer != "" {
			purl := "pkg:cargo/" + curName + "@" + curVer
			if byNameAndVer[curName] == nil {
				byNameAndVer[curName] = map[string]string{}
			}
			byNameAndVer[curName][curVer] = purl
			edgesByPURL[purl] = append([]string(nil), curDeps...)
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
		curName, curVer, curSum, curDeps, inDepsArray = "", "", "", nil, false
	}
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "[[package]]" {
			flush()
			continue
		}
		if inDepsArray {
			if strings.HasPrefix(line, "]") {
				inDepsArray = false
				continue
			}
			spec := strings.TrimSpace(strings.Trim(line, `"', `))
			if spec != "" {
				curDeps = append(curDeps, spec)
			}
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
			case "dependencies":
				if strings.HasPrefix(strings.TrimSpace(v), "[") && !strings.HasSuffix(strings.TrimSpace(v), "]") {
					inDepsArray = true
				}
			}
		}
	}
	flush()
	if count == 0 {
		return fmt.Errorf("%w: Cargo.lock contains no resolved packages", ErrInvalidSBOM)
	}
	for crate, constraint := range direct {
		vers := byNameAndVer[crate]
		if len(vers) == 0 {
			return fmt.Errorf("%w: Cargo.toml dependency %q missing from Cargo.lock", ErrLockfileManifestMismatch, crate)
		}
		matched := false
		for v := range vers {
			if semverSatisfies(constraint, v) {
				matched = true
				break
			}
		}
		if !matched {
			return fmt.Errorf("%w: Cargo.toml %q (%s) incompatible with Cargo.lock versions", ErrLockfileManifestMismatch, crate, constraint)
		}
	}
	for parentPURL, specs := range edgesByPURL {
		if depEdges[parentPURL] == nil {
			depEdges[parentPURL] = map[string]bool{}
		}
		for _, spec := range specs {
			fields := strings.Fields(spec)
			if len(fields) == 0 {
				continue
			}
			depName := fields[0]
			vers := byNameAndVer[depName]
			if len(vers) == 0 {
				continue
			}
			if len(fields) >= 2 && !strings.HasPrefix(fields[1], "(") {
				if targetPURL, ok := vers[fields[1]]; ok {
					depEdges[parentPURL][targetPURL] = true
				}
				continue
			}
			if len(vers) > 1 {
				return fmt.Errorf("%w: ambiguous Cargo.lock dependency %q across %d versions without explicit version", ErrInvalidSBOM, depName, len(vers))
			}
			for _, targetPURL := range vers {
				depEdges[parentPURL][targetPURL] = true
			}
		}
	}
	return nil
}
