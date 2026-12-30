package workspace

import (
	"fmt"
	"sort"
	"strings"
)

// ComponentIDs returns the deterministic sorted list of component IDs.
func (p Project) ComponentIDs() []string {
	ids := make([]string, 0, len(p.Components))
	for _, c := range p.Components {
		ids = append(ids, c.ID)
	}
	sort.Strings(ids)
	return ids
}

// ResolveComponent resolves an explicit component selection or auto-selects the
// single component. Exact IDs resolve unambiguously; ambiguous aliases (such as a
// shared root directory with multiple language manifests) require an exact ID.
func (p Project) ResolveComponent(requested string) (Component, error) {
	req := strings.TrimSpace(requested)
	if req == "" {
		switch len(p.Components) {
		case 0:
			return Component{}, fmt.Errorf("%w: repository has no recognized component manifests", ErrNoComponent)
		case 1:
			return p.Components[0], nil
		default:
			return Component{}, fmt.Errorf("%w: select one of %s", ErrAmbiguousComponent, strings.Join(p.ComponentIDs(), ", "))
		}
	}
	for _, c := range p.Components {
		if c.ID == req {
			return c, nil
		}
	}
	norm, err := NormalizeRelPath(req)
	if err != nil {
		return Component{}, fmt.Errorf("%w: %q", ErrInvalidTarget, requested)
	}
	rootAlias := req == "root" || req == "." || norm == ""
	var matches []Component
	for _, c := range p.Components {
		if rootAlias {
			if c.Root == "" {
				matches = append(matches, c)
			}
			continue
		}
		if c.Root == norm || c.Manifest == norm {
			matches = append(matches, c)
		}
	}
	switch len(matches) {
	case 0:
		return Component{}, fmt.Errorf("%w: %q (available: %s)", ErrUnknownComponent, requested, strings.Join(p.ComponentIDs(), ", "))
	case 1:
		return matches[0], nil
	default:
		ids := make([]string, 0, len(matches))
		for _, c := range matches {
			ids = append(ids, c.ID)
		}
		sort.Strings(ids)
		return Component{}, fmt.Errorf("%w: %q matches %s; use an exact component ID", ErrAmbiguousComponent, requested, strings.Join(ids, ", "))
	}
}

// ResolveForLanguage resolves a component filtered by task/LSP language.
// Language aliases: js/ts/node -> node|typescript, golang -> go, cargo -> rust.
func (p Project) ResolveForLanguage(language, requested string) (Component, error) {
	lang := normalizeLanguage(language)
	req := strings.TrimSpace(requested)
	if req != "" {
		// Exact IDs are authoritative; still verify the language matches.
		for _, c := range p.Components {
			if c.ID == req {
				if !componentMatchesLanguage(c, lang) {
					return Component{}, fmt.Errorf("%w: component %q (%s) does not match language %q", ErrInvalidTarget, c.ID, c.Language, language)
				}
				return c, nil
			}
		}
		norm, err := NormalizeRelPath(req)
		if err != nil {
			return Component{}, fmt.Errorf("%w: %q", ErrInvalidTarget, requested)
		}
		rootAlias := req == "root" || req == "." || norm == ""
		var aliasMatches []Component
		for _, c := range p.Components {
			if rootAlias {
				if c.Root == "" {
					aliasMatches = append(aliasMatches, c)
				}
				continue
			}
			if c.Root == norm || c.Manifest == norm {
				aliasMatches = append(aliasMatches, c)
			}
		}
		if len(aliasMatches) == 0 {
			return Component{}, fmt.Errorf("%w: %q (available: %s)", ErrUnknownComponent, requested, strings.Join(p.ComponentIDs(), ", "))
		}
		// Filter by language before deciding ambiguity.
		var eligible []Component
		for _, c := range aliasMatches {
			if componentMatchesLanguage(c, lang) {
				eligible = append(eligible, c)
			}
		}
		switch len(eligible) {
		case 0:
			return Component{}, fmt.Errorf("%w: %q does not match language %q", ErrInvalidTarget, requested, language)
		case 1:
			return eligible[0], nil
		default:
			ids := make([]string, 0, len(eligible))
			for _, c := range eligible {
				ids = append(ids, c.ID)
			}
			sort.Strings(ids)
			return Component{}, fmt.Errorf("%w: %q matches %s for language %q; select one explicitly", ErrAmbiguousComponent, requested, strings.Join(ids, ", "), language)
		}
	}
	var eligible []Component
	for _, c := range p.Components {
		if componentMatchesLanguage(c, lang) {
			eligible = append(eligible, c)
		}
	}
	switch len(eligible) {
	case 0:
		return Component{}, fmt.Errorf("%w: no component matches language %q (available: %s)", ErrNoComponent, language, strings.Join(p.ComponentIDs(), ", "))
	case 1:
		return eligible[0], nil
	default:
		ids := make([]string, 0, len(eligible))
		for _, c := range eligible {
			ids = append(ids, c.ID)
		}
		sort.Strings(ids)
		return Component{}, fmt.Errorf("%w: language %q matches %s; select one explicitly", ErrAmbiguousComponent, language, strings.Join(ids, ", "))
	}
}

// ContainsPath reports whether relPath is inside the component's root.
func ContainsPath(c Component, relPath string) bool {
	clean, err := NormalizeRelPath(relPath)
	if err != nil || clean == "" {
		return false
	}
	if c.Root == "" {
		return true
	}
	return clean == c.Root || strings.HasPrefix(clean, c.Root+"/")
}

// ResolveForPath resolves the deepest component whose root contains relPath.
// When several components share the same root, an unambiguous language match is required.
func (p Project) ResolveForPath(relPath, language string) (Component, error) {
	clean, err := NormalizeRelPath(relPath)
	if err != nil {
		return Component{}, fmt.Errorf("%w: %q", ErrInvalidTarget, relPath)
	}
	lang := normalizeLanguage(language)
	bestLen := -1
	var best []Component
	for _, c := range p.Components {
		if !componentMatchesLanguage(c, lang) {
			continue
		}
		if c.Root == "" || clean == c.Root || strings.HasPrefix(clean, c.Root+"/") {
			l := len(c.Root)
			if l > bestLen {
				bestLen = l
				best = []Component{c}
			} else if l == bestLen {
				best = append(best, c)
			}
		}
	}
	if len(best) == 1 {
		return best[0], nil
	}
	if len(best) > 1 {
		ids := make([]string, 0, len(best))
		for _, c := range best {
			ids = append(ids, c.ID)
		}
		sort.Strings(ids)
		return Component{}, fmt.Errorf("%w: path %q matches %s; select one explicitly", ErrAmbiguousComponent, relPath, strings.Join(ids, ", "))
	}
	if clean == "" {
		return p.ResolveForLanguage(language, "")
	}
	return Component{}, fmt.Errorf("%w: path %q is not inside any eligible %s component", ErrNoComponent, relPath, language)
}

func normalizeLanguage(language string) string {
	switch strings.ToLower(strings.TrimSpace(language)) {
	case "go", "golang":
		return "go"
	case "rust", "cargo":
		return "rust"
	case "node", "nodejs", "javascript", "js":
		return "node"
	case "typescript", "ts":
		return "typescript"
	case "", "any", "all":
		return ""
	default:
		return strings.ToLower(strings.TrimSpace(language))
	}
}

func componentMatchesLanguage(c Component, lang string) bool {
	if lang == "" {
		return true
	}
	switch lang {
	case "node":
		return c.Language == "node" || c.Language == "typescript"
	case "typescript":
		return c.Language == "typescript"
	default:
		return c.Language == lang
	}
}

// RequiredFile resolves a task profile's required file relative to its component
// root, falling back to the component/workspace lockfile location.
func (p Project) RequiredFile(c Component, required string) (string, bool) {
	clean, err := NormalizeRelPath(required)
	if err != nil || clean == "" {
		return "", false
	}
	candidate := joinRepo(c.Root, clean)
	if c.Lockfile != "" && lockFileAliases(pathBase(clean)) && pathBase(c.Lockfile) == pathBase(clean) {
		return c.Lockfile, true
	}
	return candidate, true
}

func pathBase(p string) string {
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[i+1:]
	}
	return p
}

func lockFileAliases(name string) bool {
	switch name {
	case "package-lock.json", "npm-shrinkwrap.json", "Cargo.lock", "go.sum":
		return true
	}
	return false
}

// ManifestRequiredFiles validates that all required task files exist according
// to the component manifest/lock resolution.
func (p Project) MissingRequiredFiles(c Component, required []string, exists func(repoRel string) bool) []string {
	var missing []string
	for _, req := range required {
		clean, err := NormalizeRelPath(req)
		if err != nil || clean == "" {
			missing = append(missing, req)
			continue
		}
		if lockFileAliases(pathBase(clean)) && c.Lockfile != "" && pathBase(c.Lockfile) == pathBase(clean) {
			if exists(c.Lockfile) {
				continue
			}
			missing = append(missing, req)
			continue
		}
		cand := joinRepo(c.Root, clean)
		if !exists(cand) {
			missing = append(missing, req)
		}
	}
	return missing
}

// ComponentByID returns a component by exact ID.
func (p Project) ComponentByID(id string) (Component, bool) {
	for _, c := range p.Components {
		if c.ID == id {
			return c, true
		}
	}
	return Component{}, false
}
