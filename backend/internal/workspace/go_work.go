package workspace

import (
	"crypto/sha256"
	"encoding/hex"
	"path"
	"sort"
	"strings"

	"golang.org/x/mod/modfile"
)

// GoWorkspaceReplacement records one validated local replacement directive.
type GoWorkspaceReplacement struct {
	OldPath string `json:"oldPath"`
	OldVers string `json:"oldVersion,omitempty"`
	NewDir  string `json:"newDir"` // repo-relative replacement directory ("" = root)
}

// parseGoModuleName statically extracts the module directive from go.mod bytes.
func parseGoModuleName(raw []byte) string {
	f, err := modfile.Parse("go.mod", raw, nil)
	if err != nil || f.Module == nil {
		return ""
	}
	return f.Module.Mod.Path
}

// parseGoWork statically parses and validates the root go.work file using the
// official x/mod/modfile parser. Every use and local replace directive must
// resolve inside the repository to a directory containing a valid go.mod;
// remote replacements, toolchain switching directives, escaping paths, and
// malformed syntax fail closed.
func parseGoWork(paths []string, read func(string) ([]byte, bool), addWarning func(string)) (*GoWorkspaceInfo, []string) {
	pathSet := make(map[string]bool, len(paths))
	for _, p := range paths {
		pathSet[p] = true
	}
	if !pathSet["go.work"] {
		return nil, nil
	}
	raw, ok := read("go.work")
	if !ok {
		return &GoWorkspaceInfo{Path: "go.work", Valid: false, Reason: "go.work is unreadable"}, nil
	}
	info := &GoWorkspaceInfo{Path: "go.work", Valid: true}
	info.SHA256 = sha256HexBytes(raw)
	if sumRaw, ok := read("go.work.sum"); ok {
		info.WorkSumSHA256 = sha256HexBytes(sumRaw)
	}
	fail := func(reason string) (*GoWorkspaceInfo, []string) {
		info.Valid = false
		info.Reason = reason
		addWarning(reason)
		return info, nil
	}
	work, err := modfile.ParseWork("go.work", raw, nil)
	if err != nil {
		return fail("invalid go.work syntax: " + err.Error())
	}
	if work.Go == nil || strings.TrimSpace(work.Go.Version) == "" {
		return fail("go.work must declare a go directive")
	}
	if work.Toolchain != nil && strings.TrimSpace(work.Toolchain.Name) != "" {
		return fail("go.work toolchain directive is not permitted; Workspace pins toolchains explicitly")
	}
	if len(work.Use) == 0 {
		return fail("go.work declares no use directives")
	}

	seen := map[string]bool{}
	var members []string
	memberMods := map[string][]byte{}
	for _, use := range work.Use {
		rawPath := strings.TrimSpace(use.Path)
		dir, display, err := normalizeGoWorkUsePath(rawPath)
		if err != nil {
			return fail("go.work use path rejected: " + rawPath + " (" + err.Error() + ")")
		}
		if seen[dir] {
			return fail("go.work repeats use path: " + display)
		}
		seen[dir] = true
		modPath := "go.mod"
		if dir != "" {
			modPath = dir + "/go.mod"
		}
		if !pathSet[modPath] {
			return fail("go.work use path " + display + " has no go.mod")
		}
		modRaw, ok := read(modPath)
		if !ok {
			return fail("go.work use path " + display + " has an unreadable go.mod")
		}
		if err := validateParticipatingGoMod(modPath, dir, modRaw, pathSet); err != nil {
			return fail(err.Error())
		}
		memberMods[dir] = modRaw
		members = append(members, dir)
		info.Use = append(info.Use, display)
	}

	var replacements []GoWorkspaceReplacement
	for _, rep := range work.Replace {
		if strings.TrimSpace(rep.New.Version) != "" {
			return fail("go.work replace to module version " + rep.New.Path + " " + rep.New.Version + " is not supported in sandbox workspace mode (local repository replacements only)")
		}
		dir, display, err := normalizeGoWorkReplacePath(rep.New.Path)
		if err != nil {
			return fail("go.work replace path rejected: " + rep.New.Path + " (" + err.Error() + ")")
		}
		modPath := "go.mod"
		if dir != "" {
			modPath = dir + "/go.mod"
		}
		if !pathSet[modPath] {
			return fail("go.work replace path " + display + " has no go.mod")
		}
		if _, ok := read(modPath); !ok {
			return fail("go.work replace path " + display + " has an unreadable go.mod")
		}
		replacements = append(replacements, GoWorkspaceReplacement{
			OldPath: rep.Old.Path,
			OldVers: rep.Old.Version,
			NewDir:  dir,
		})
	}
	info.Replacements = replacements
	_ = memberMods
	sort.Strings(members)
	if info.Use == nil {
		info.Use = []string{}
	}
	return info, members
}

func validateParticipatingGoMod(modPath, dir string, raw []byte, pathSet map[string]bool) error {
	mod, err := modfile.Parse(modPath, raw, nil)
	if err != nil {
		return &goWorkValidationError{"participating " + modPath + " is invalid: " + err.Error()}
	}
	for _, rep := range mod.Replace {
		if strings.TrimSpace(rep.New.Version) != "" {
			return &goWorkValidationError{"participating " + modPath + " replace to module version " + rep.New.Path + " " + rep.New.Version + " is not supported in sandbox workspace mode (local repository replacements only)"}
		}
		relPath := strings.TrimSpace(rep.New.Path)
		if relPath == "" {
			return &goWorkValidationError{"participating " + modPath + " replace path is empty"}
		}
		if strings.ContainsAny(relPath, "\\\x00") || strings.HasPrefix(relPath, "/") || isWindowsAbsPath(relPath) {
			return &goWorkValidationError{"participating " + modPath + " replace path escapes repository: " + relPath}
		}
		joined := relPath
		if dir != "" {
			joined = path.Join(dir, relPath)
		}
		clean := path.Clean(joined)
		if clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
			return &goWorkValidationError{"participating " + modPath + " replace path escapes repository: " + relPath}
		}
		if clean == "." {
			clean = ""
		}
		targetMod := "go.mod"
		if clean != "" {
			targetMod = clean + "/go.mod"
		}
		if !pathSet[targetMod] {
			return &goWorkValidationError{"participating " + modPath + " replace target " + relPath + " has no go.mod"}
		}
	}
	return nil
}

type goWorkValidationError struct{ msg string }

func (e *goWorkValidationError) Error() string { return e.msg }

func normalizeGoWorkUsePath(raw string) (dir, display string, err error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, "\\\x00") || strings.HasPrefix(raw, "/") || isWindowsAbsPath(raw) {
		return "", "", &goWorkValidationError{"must be a repository-relative path"}
	}
	for _, seg := range strings.Split(raw, "/") {
		if seg == ".." {
			return "", "", &goWorkValidationError{"parent traversal is not permitted"}
		}
		if seg == "" && raw != "/" {
			// Allow "./apps/api" leading dot and trailing slash normalization; reject empty inner segments.
			continue
		}
	}
	trimmed := strings.TrimPrefix(raw, "./")
	trimmed = strings.TrimSuffix(trimmed, "/")
	if trimmed == "" || trimmed == "." {
		return "", ".", nil
	}
	if strings.Contains(trimmed, ":") {
		return "", "", &goWorkValidationError{"volume/colon path is not permitted"}
	}
	clean := path.Clean(trimmed)
	if clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
		return "", "", &goWorkValidationError{"path escapes repository"}
	}
	return clean, clean, nil
}

func normalizeGoWorkReplacePath(raw string) (dir, display string, err error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, "\\\x00") || strings.HasPrefix(raw, "/") || isWindowsAbsPath(raw) {
		return "", "", &goWorkValidationError{"must be a repository-relative path"}
	}
	// Replacement paths are relative to the go.work directory (repository root).
	for _, seg := range strings.Split(raw, "/") {
		if seg == ".." {
			return "", "", &goWorkValidationError{"parent traversal is not permitted"}
		}
	}
	trimmed := strings.TrimPrefix(raw, "./")
	trimmed = strings.TrimSuffix(trimmed, "/")
	if trimmed == "" || trimmed == "." {
		return "", ".", nil
	}
	if strings.Contains(trimmed, ":") {
		return "", "", &goWorkValidationError{"volume/colon path is not permitted"}
	}
	clean := path.Clean(trimmed)
	if clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
		return "", "", &goWorkValidationError{"path escapes repository"}
	}
	return clean, clean, nil
}

func isWindowsAbsPath(s string) bool {
	if len(s) >= 2 && s[1] == ':' {
		if (s[0] >= 'a' && s[0] <= 'z') || (s[0] >= 'A' && s[0] <= 'Z') {
			return true
		}
	}
	return strings.HasPrefix(s, `\\`) || strings.HasPrefix(s, `//`)
}

func sha256HexBytes(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
