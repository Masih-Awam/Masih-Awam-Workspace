package workspace

import (
	"sort"
	"strings"
)

// parseGoModuleName statically extracts the module directive from go.mod bytes.
func parseGoModuleName(raw []byte) string {
	for _, line := range strings.Split(string(raw), "\n") {
		if idx := strings.Index(line, "//"); idx >= 0 {
			line = line[:idx]
		}
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "module") {
			rest := strings.TrimSpace(strings.TrimPrefix(line, "module"))
			rest = strings.Trim(rest, `"'`)
			if rest != "" {
				return rest
			}
		}
	}
	return ""
}

// parseGoWork statically parses a root go.work file and validates every local
// `use` directive stays inside the repository and points at a Go module.
func parseGoWork(paths []string, read func(string) ([]byte, bool), addWarning func(string)) (*GoWorkspaceInfo, []string) {
	hasWork := false
	for _, p := range paths {
		if p == "go.work" {
			hasWork = true
			break
		}
	}
	if !hasWork {
		return nil, nil
	}
	raw, ok := read("go.work")
	if !ok {
		return &GoWorkspaceInfo{Path: "go.work", Valid: false, Reason: "go.work is unreadable"}, nil
	}
	info := &GoWorkspaceInfo{Path: "go.work", Valid: true}
	var uses []string
	inBlock := false
	for _, rawLine := range strings.Split(string(raw), "\n") {
		line := rawLine
		if idx := strings.Index(line, "//"); idx >= 0 {
			line = line[:idx]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if inBlock {
			if line == ")" {
				inBlock = false
				continue
			}
			uses = append(uses, strings.Trim(line, `",`))
			continue
		}
		if strings.HasPrefix(line, "use") {
			rest := strings.TrimSpace(strings.TrimPrefix(line, "use"))
			if rest == "(" {
				inBlock = true
				continue
			}
			rest = strings.TrimPrefix(rest, "(")
			rest = strings.TrimSuffix(rest, ")")
			rest = strings.TrimSpace(strings.Trim(rest, `"'`))
			if rest != "" {
				uses = append(uses, rest)
			}
		}
	}
	if len(uses) == 0 {
		info.Valid = false
		info.Reason = "go.work declares no use directives"
		addWarning(info.Reason)
		return info, nil
	}
	seen := map[string]bool{}
	var members []string
	for _, rawUse := range uses {
		norm := strings.TrimSpace(strings.Trim(rawUse, `"'`))
		if norm == "." || norm == "./" {
			members = append(members, "")
			info.Use = append(info.Use, ".")
			continue
		}
		clean, err := NormalizeRelPath(norm)
		if err != nil || strings.HasPrefix(norm, "/") || strings.Contains(norm, "..") {
			info.Valid = false
			info.Reason = "go.work use path is outside the repository: " + rawUse
			addWarning(info.Reason)
			continue
		}
		if !pathHasFile(paths, clean+"/go.mod") {
			info.Valid = false
			info.Reason = "go.work use path " + clean + " has no go.mod"
			addWarning(info.Reason)
			continue
		}
		if !seen[clean] {
			seen[clean] = true
			members = append(members, clean)
			info.Use = append(info.Use, clean)
		}
	}
	sort.Strings(members)
	if !info.Valid {
		members = nil
	}
	return info, members
}

func pathHasFile(paths []string, target string) bool {
	i := sort.SearchStrings(paths, target)
	return i < len(paths) && paths[i] == target
}
