// Package skills implements the canonical Agent Skills registry, agentskills.io
// frontmatter validation, deterministic tar.gz bundling, verified atomic installation,
// and metadata-only lazy skill routing.
package skills

import (
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

const (
	MaxFrontmatterBytes = 16 * 1024
	MaxSkillLines       = 500
	MaxSkillNameLen     = 64
	MaxSkillDescLen     = 1024
	MaxCompatLen        = 500
)

var (
	skillNameRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	mdRelLinkRe = regexp.MustCompile(`\[[^\]]+\]\(((?:references|assets|scripts)/[^)#\s]+)\)`)
)

// Frontmatter represents parsed YAML frontmatter conforming to https://agentskills.io/specification.
type Frontmatter struct {
	Name          string            `yaml:"name"`
	Description   string            `yaml:"description"`
	License       string            `yaml:"license,omitempty"`
	Compatibility string            `yaml:"compatibility,omitempty"`
	Metadata      map[string]string `yaml:"metadata,omitempty"`
	AllowedTools  string            `yaml:"allowed-tools,omitempty"` // Advisory only; never server authorization.
}

// ParsedSkill holds validated frontmatter, markdown body, and metrics for one SKILL.md.
type ParsedSkill struct {
	Frontmatter             Frontmatter
	Body                    string
	Lines                   int
	EstimatedMetadataTokens int
	EstimatedBodyTokens     int
	References              []string
}

// ParseAndValidateSkill parses a SKILL.md file using bounded YAML frontmatter parsing and
// validates it against https://agentskills.io/specification.
func ParseAndValidateSkill(dirName string, raw []byte, skillsFS fs.FS) (ParsedSkill, error) {
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return ParsedSkill{}, fmt.Errorf("skill %q: SKILL.md must start with YAML frontmatter '---'", dirName)
	}
	rest := text[len("---\n"):]
	end := strings.Index(rest, "\n---\n")
	if end < 0 {
		if strings.HasSuffix(rest, "\n---") {
			end = len(rest) - len("\n---")
		} else {
			return ParsedSkill{}, fmt.Errorf("skill %q: unterminated YAML frontmatter", dirName)
		}
	}
	fmRaw := rest[:end]
	if len(fmRaw) > MaxFrontmatterBytes {
		return ParsedSkill{}, fmt.Errorf("skill %q: YAML frontmatter exceeds %d bytes", dirName, MaxFrontmatterBytes)
	}
	var fm Frontmatter
	if err := yaml.Unmarshal([]byte(fmRaw), &fm); err != nil {
		return ParsedSkill{}, fmt.Errorf("skill %q: invalid YAML frontmatter: %w", dirName, err)
	}
	fm.Name = strings.TrimSpace(fm.Name)
	fm.Description = strings.TrimSpace(fm.Description)
	if fm.Name == "" || len(fm.Name) > MaxSkillNameLen || !skillNameRe.MatchString(fm.Name) {
		return ParsedSkill{}, fmt.Errorf("skill %q: invalid frontmatter name %q (must match ^[a-z0-9]+(-[a-z0-9]+)*$, max %d)", dirName, fm.Name, MaxSkillNameLen)
	}
	if fm.Name != dirName {
		return ParsedSkill{}, fmt.Errorf("skill %q: frontmatter name %q does not match directory name", dirName, fm.Name)
	}
	if fm.Description == "" || len(fm.Description) > MaxSkillDescLen {
		return ParsedSkill{}, fmt.Errorf("skill %q: description must be 1..%d chars (got %d)", dirName, MaxSkillDescLen, len(fm.Description))
	}
	if len(fm.Compatibility) > MaxCompatLen {
		return ParsedSkill{}, fmt.Errorf("skill %q: compatibility exceeds %d chars", dirName, MaxCompatLen)
	}

	body := ""
	after := rest[end+len("\n---"):]
	body = strings.TrimPrefix(after, "\n")

	lines := countLines(text)
	if lines > MaxSkillLines {
		return ParsedSkill{}, fmt.Errorf("skill %q: SKILL.md has %d lines, exceeding progressive-disclosure limit of %d", dirName, lines, MaxSkillLines)
	}

	refs := extractAndValidateRefs(dirName, body, skillsFS)
	if skillsFS != nil {
		for _, ref := range refs {
			full := path.Join(dirName, ref)
			if !fs.ValidPath(full) {
				return ParsedSkill{}, fmt.Errorf("skill %q: invalid reference path %q", dirName, ref)
			}
			if _, err := fs.Stat(skillsFS, full); err != nil {
				return ParsedSkill{}, fmt.Errorf("skill %q: missing referenced file %q", dirName, full)
			}
		}
	}

	return ParsedSkill{
		Frontmatter:             fm,
		Body:                    body,
		Lines:                   lines,
		EstimatedMetadataTokens: EstimateTokens(fm.Name + " " + fm.Description),
		EstimatedBodyTokens:     EstimateTokens(text),
		References:              refs,
	}, nil
}

func extractAndValidateRefs(dirName, body string, _ fs.FS) []string {
	matches := mdRelLinkRe.FindAllStringSubmatch(body, -1)
	seen := map[string]bool{}
	var out []string
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		ref := path.Clean(strings.TrimSpace(m[1]))
		if ref == "." || strings.HasPrefix(ref, "..") || path.IsAbs(ref) {
			continue
		}
		if !seen[ref] {
			seen[ref] = true
			out = append(out, ref)
		}
	}
	sort.Strings(out)
	_ = dirName
	return out
}

// EstimateTokens approximates LLM token count (~4 chars/token) for budget reporting.
func EstimateTokens(s string) int {
	n := len(strings.TrimSpace(s))
	if n == 0 {
		return 0
	}
	return (n + 3) / 4
}

func countLines(s string) int {
	if s == "" {
		return 0
	}
	n := strings.Count(s, "\n")
	if !strings.HasSuffix(s, "\n") {
		n++
	}
	return n
}
