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
// single component. Multiple components always require an explicit selection.
func (p Project) ResolveComponent(requested string) (Component, error) {
	req := strings.TrimSpace(requested)
	if req != "" {
		norm, err := NormalizeRelPath(req)
		if err != nil {
			return Component{}, fmt.Errorf("%w: %q", ErrInvalidTarget, requested)
		}
		if norm == "" {
			norm = "root"
		}
		for _, c := range p.Components {
			if c.ID == req || c.ID == norm || (c.Root == "" && req == "root") {
				return c, nil
			}
			if c.Root != "" && c.Root == strings.TrimPrefix(req, "./") {
				return c, nil
			}
			if c.Manifest == norm {
				return c, nil
			}
		}
		return Component{}, fmt.Errorf("%w: %q (available: %s)", ErrUnknownComponent, requested, strings.Join(p.ComponentIDs(), ", "))
	}
	switch len(p.Components) {
	case 0:
		return Component{}, fmt.Errorf("%w: repository has no recognized component manifests", ErrNoComponent)
	case 1:
		return p.Components[0], nil
	default:
		return Component{}, fmt.Errorf("%w: select one of %s", ErrAmbiguousComponent, strings.Join(p.ComponentIDs(), ", "))
	}
}

// ResolveForLanguage resolves a component filtered by task/LSP language.
// Language aliases: js/ts/node -> node|typescript, golang -> go, cargo -> rust.
func (p Project) ResolveForLanguage(language, requested string) (Component, error) {
	lang := normalizeLanguage(language)
	var eligible []Component
	for _, c := range p.Components {
		if !componentMatchesLanguage(c, lang) {
			continue
		}
		eligible = append(eligible, c)
	}
	if strings.TrimSpace(requested) != "" {
		req := strings.TrimSpace(requested)
		for _, c := range p.Components {
			if c.ID == req || (c.Root == "" && req == "root") || c.Manifest == req || c.Root == req {
				if !componentMatchesLanguage(c, lang) {
					return Component{}, fmt.Errorf("%w: component %q (%s) does not match language %q", ErrInvalidTarget, c.ID, c.Language, language)
				}
				return c, nil
			}
		}
		return Component{}, fmt.Errorf("%w: %q (available: %s)", ErrUnknownComponent, requested, strings.Join(p.ComponentIDs(), ", "))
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
