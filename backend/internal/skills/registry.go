package skills

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/governance"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/webui"
)

const (
	ModeUniversal = "universal"
	ModeShared    = "shared"
	ModeLowCode   = "lowcode"
	ModeHighCode  = "highcode"
)

// FileEntry describes one file inside a canonical skill directory.
type FileEntry struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// Entry represents a validated skill in the canonical catalog.
type Entry struct {
	Name                    string      `json:"name"`
	Description             string      `json:"description"`
	Mode                    string      `json:"mode"` // universal | shared | lowcode | highcode
	Version                 string      `json:"version,omitempty"`
	Lines                   int         `json:"lines"`
	EstimatedMetadataTokens int         `json:"estimatedMetadataTokens"`
	EstimatedBodyTokens     int         `json:"estimatedBodyTokens"`
	References              []string    `json:"references,omitempty"`
	AdvisoryAllowedTools    string      `json:"advisoryAllowedTools,omitempty"`
	Files                   []FileEntry `json:"files"`
}

// Catalog holds the complete validated skill catalog and deterministic bundle digest.
type Catalog struct {
	ManifestVersion string  `json:"manifestVersion"`
	PolicyVersion   string  `json:"policyVersion"`
	BundleDigest    string  `json:"bundleDigest"`
	SkillCount      int     `json:"skillCount"`
	Skills          []Entry `json:"skills"`
}

var modeBySkill = map[string]string{
	"engineering-constitution":       ModeUniversal,
	"masih-awam-workspace":           ModeShared,
	"product-scoping-requirements":   ModeShared,
	"data-logic-architecture":        ModeShared,
	"design-system-tokens":           ModeShared,
	"anti-ai-slop":                   ModeShared,
	"ui-layout-composition":          ModeShared,
	"frontend-design-craft":          ModeShared,
	"ux-copywriting-microcopy":       ModeShared,
	"ux-usability-flow-architecture": ModeShared,
	"visual-qa-self-review":          ModeShared,
	"competitive-research-teardown":  ModeShared,
	"accessibility-responsive-audit": ModeShared,
	"data-visualization-dashboards":  ModeShared,
	"svg-design-mastery":             ModeShared,
	"gsap-motion":                    ModeShared,
	"threejs-3d-scenes":              ModeShared,
	"remotion-programmatic-video":    ModeShared,
	"art-direction-image-prompting":  ModeShared,
	"highcode-core":                  ModeHighCode,
	"highcode-checkout-handoff":      ModeHighCode,
	"highcode-languages":             ModeHighCode,
	"highcode-media-neutral":         ModeHighCode,
	"highcode-verify-before-publish": ModeHighCode,
}

// SkillMode returns the canonical applicability mode for a skill name.
func SkillMode(name string) string {
	if m, ok := modeBySkill[name]; ok {
		return m
	}
	return ModeLowCode
}

// LoadDefaultCatalog loads and validates the embedded canonical skills catalog.
func LoadDefaultCatalog() (Catalog, []byte, error) {
	skillsFS, err := webui.SkillsFS()
	if err != nil {
		return Catalog{}, nil, fmt.Errorf("skills filesystem unavailable: %w", err)
	}
	return BuildCatalogFromFS(skillsFS)
}

// BuildCatalogFromFS validates every skill directory in skillsFS and builds a deterministic Catalog + bundle.
func BuildCatalogFromFS(skillsFS fs.FS) (Catalog, []byte, error) {
	entries, err := fs.ReadDir(skillsFS, ".")
	if err != nil {
		return Catalog{}, nil, fmt.Errorf("read skills root: %w", err)
	}

	filesBySkill := map[string][]FileEntry{}
	var skillNames []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		skillNames = append(skillNames, name)
	}
	sort.Strings(skillNames)

	if err := fs.WalkDir(skillsFS, ".", func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() || p == "." {
			return walkErr
		}
		parts := strings.Split(p, "/")
		if len(parts) < 2 {
			return nil
		}
		raw, rErr := fs.ReadFile(skillsFS, p)
		if rErr != nil {
			return rErr
		}
		sum := sha256.Sum256(raw)
		filesBySkill[parts[0]] = append(filesBySkill[parts[0]], FileEntry{
			Path:   p,
			SHA256: hex.EncodeToString(sum[:]),
			Size:   int64(len(raw)),
		})
		return nil
	}); err != nil {
		return Catalog{}, nil, fmt.Errorf("walk skills fs: %w", err)
	}

	skillsOut := make([]Entry, 0, len(skillNames))
	for _, name := range skillNames {
		raw, rErr := fs.ReadFile(skillsFS, name+"/SKILL.md")
		if rErr != nil {
			return Catalog{}, nil, fmt.Errorf("skill %q missing SKILL.md: %w", name, rErr)
		}
		parsed, vErr := ParseAndValidateSkill(name, raw, skillsFS)
		if vErr != nil {
			return Catalog{}, nil, vErr
		}
		files := filesBySkill[name]
		sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
		ver := parsed.Frontmatter.Metadata["version"]
		if ver == "" {
			ver = "1.0.0"
		}
		skillsOut = append(skillsOut, Entry{
			Name:                    parsed.Frontmatter.Name,
			Description:             parsed.Frontmatter.Description,
			Mode:                    SkillMode(name),
			Version:                 ver,
			Lines:                   parsed.Lines,
			EstimatedMetadataTokens: parsed.EstimatedMetadataTokens,
			EstimatedBodyTokens:     parsed.EstimatedBodyTokens,
			References:              parsed.References,
			AdvisoryAllowedTools:    parsed.Frontmatter.AllowedTools,
			Files:                   files,
		})
	}

	bundleBytes, bundleDigest, err := BuildDeterministicBundle(skillsFS)
	if err != nil {
		return Catalog{}, nil, err
	}

	return Catalog{
		ManifestVersion: "skills-v2-" + bundleDigest[:12],
		PolicyVersion:   governance.PolicyVersion,
		BundleDigest:    bundleDigest,
		SkillCount:      len(skillsOut),
		Skills:          skillsOut,
	}, bundleBytes, nil
}
