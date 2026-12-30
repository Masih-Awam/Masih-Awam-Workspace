// Package workspace implements bounded, static, revision-bound discovery of a
// High-Code repository's project components, workspace membership, and
// repository-owned agent instructions. It never executes project code, scripts,
// package managers, or toolchains.
package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

const SchemaVersion = 1

// Discovery errors are stable sentinels used by HTTP/MCP adapters.
var (
	ErrInvalidTarget      = errors.New("invalid project-relative path")
	ErrUnknownComponent   = errors.New("unknown project component")
	ErrAmbiguousComponent = errors.New("ambiguous project component selection required")
	ErrNoComponent        = errors.New("no eligible project component found")
)

// Component is one independently runnable/analyzable unit of a repository.
type Component struct {
	ID              string `json:"id"`          // "root" or repo-relative directory
	Root            string `json:"root"`        // "" for repo root, else slash-separated repo-relative dir
	TaskWorkDir     string `json:"taskWorkDir"` // "" for repo root, else repo-relative dir
	Language        string `json:"language"`    // go | rust | node | typescript | multi
	Kind            string `json:"kind"`        // app | api | web | cli | worker | library | unknown
	Name            string `json:"name,omitempty"`
	Manifest        string `json:"manifest"` // repo-relative manifest path
	Lockfile        string `json:"lockfile,omitempty"`
	LockRoot        string `json:"lockRoot,omitempty"`
	Entrypoint      string `json:"entrypoint,omitempty"`
	WorkspaceKind   string `json:"workspaceKind,omitempty"` // npm | cargo | go.work
	WorkspaceRoot   string `json:"workspaceRoot,omitempty"`
	WorkspaceMember string `json:"workspaceMember,omitempty"`
}

// GoWorkspaceInfo records statically validated go.work policy state.
type GoWorkspaceInfo struct {
	Path   string   `json:"path,omitempty"`
	Use    []string `json:"use,omitempty"`
	Valid  bool     `json:"valid"`
	Reason string   `json:"reason,omitempty"`
}

// Project is the revision-bound discovery result for one committed source tree.
type Project struct {
	SchemaVersion int              `json:"schemaVersion"`
	Revision      int64            `json:"revision"`
	TreeDigest    string           `json:"treeDigest"`
	WorkspaceKind string           `json:"workspaceKind"` // flat | npm_workspaces | cargo_workspace | go_work | mixed
	Components    []Component      `json:"components"`
	GoWorkspace   *GoWorkspaceInfo `json:"goWorkspace,omitempty"`
	Warnings      []string         `json:"warnings,omitempty"`
}

var excludedDirSegments = map[string]bool{
	"node_modules": true, "vendor": true, "target": true, "dist": true, "build": true,
	".git": true, ".revisions": true, ".checkpoints": true, ".reports": true, ".mawam": true,
	".cache": true, "__pycache__": true, ".next": true, ".turbo": true, "coverage": true,
	".venv": true, "venv": true, ".execbroker": true,
}

func hasExcludedSegment(p string) bool {
	for _, seg := range strings.Split(p, "/") {
		if excludedDirSegments[seg] {
			return true
		}
	}
	return false
}

// NormalizeRelPath validates and normalizes a repository-relative path.
// It rejects absolute paths, drive letters, UNC/backslash forms, NUL bytes,
// traversal segments, and empty weird segments.
func NormalizeRelPath(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "." || raw == "/" {
		return "", nil
	}
	if strings.ContainsAny(raw, "\\\x00") || strings.HasPrefix(raw, "/") {
		return "", ErrInvalidTarget
	}
	if len(raw) >= 2 && raw[1] == ':' {
		return "", ErrInvalidTarget
	}
	trimmed := strings.TrimPrefix(raw, "./")
	for _, seg := range strings.Split(trimmed, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", ErrInvalidTarget
		}
		if strings.Contains(seg, ":") {
			return "", ErrInvalidTarget
		}
	}
	clean := path.Clean(trimmed)
	if clean == "." || clean == "" || !fs.ValidPath(clean) {
		return "", ErrInvalidTarget
	}
	return clean, nil
}

// FileSource supplies file metadata and content for static discovery.
type FileSource struct {
	Paths []string
	Read  func(rel string) ([]byte, bool)
}

// Discover builds the deterministic discovery contract from an in-memory file list.
func Discover(files FileSource, revision int64, treeDigest string) (Project, error) {
	paths := make([]string, 0, len(files.Paths))
	pathSet := map[string]bool{}
	for _, raw := range files.Paths {
		rel, err := NormalizeRelPath(raw)
		if err != nil || rel == "" || hasExcludedSegment(rel) {
			continue
		}
		if !pathSet[rel] {
			pathSet[rel] = true
			paths = append(paths, rel)
		}
	}
	sort.Strings(paths)
	read := func(rel string) ([]byte, bool) {
		if files.Read == nil {
			return nil, false
		}
		return files.Read(rel)
	}

	proj := Project{SchemaVersion: SchemaVersion, Revision: revision, TreeDigest: treeDigest, WorkspaceKind: "flat"}
	warnings := map[string]bool{}
	addWarning := func(msg string) { warnings[msg] = true }

	hasFile := func(rel string) bool { return pathSet[rel] }
	fileInDir := func(dir, base string) string {
		if dir == "" {
			return base
		}
		return dir + "/" + base
	}

	var components []Component
	consumed := map[string]bool{} // manifest path consumed as workspace member

	type npmManifest struct {
		Name       string            `json:"name"`
		Private    bool              `json:"private"`
		Main       string            `json:"main"`
		Bin        json.RawMessage   `json:"bin"`
		Workspaces json.RawMessage   `json:"workspaces"`
		Deps       map[string]string `json:"dependencies"`
		DevDeps    map[string]string `json:"devDependencies"`
	}
	parseNPM := func(manifest string) (npmManifest, bool) {
		raw, ok := read(manifest)
		if !ok {
			return npmManifest{}, false
		}
		var m npmManifest
		if err := json.Unmarshal(raw, &m); err != nil {
			addWarning("invalid package.json: " + manifest)
			return npmManifest{}, false
		}
		return m, true
	}
	npmPatterns := func(raw json.RawMessage) []string {
		if len(raw) == 0 {
			return nil
		}
		var arr []string
		if json.Unmarshal(raw, &arr) == nil {
			return arr
		}
		var obj struct {
			Packages []string `json:"packages"`
		}
		if json.Unmarshal(raw, &obj) == nil {
			return obj.Packages
		}
		return nil
	}
	packageDirs := []string{}
	for _, p := range paths {
		if path.Base(p) == "package.json" {
			packageDirs = append(packageDirs, parentDir(p))
		}
	}
	sort.Strings(packageDirs)

	// 1. npm workspaces.
	npmWorkspaceRoots := map[string]bool{}
	for _, dir := range packageDirs {
		manifest := fileInDir(dir, "package.json")
		m, ok := parseNPM(manifest)
		if !ok {
			continue
		}
		patterns := npmPatterns(m.Workspaces)
		if len(patterns) == 0 {
			continue
		}
		npmWorkspaceRoots[dir] = true
		matched := map[string]bool{}
		for _, pattern := range patterns {
			for _, memberDir := range packageDirs {
				if memberDir == dir || consumed[fileInDir(memberDir, "package.json")] || npmWorkspaceRoots[memberDir] && memberDir != dir {
					continue
				}
				rel, ok := relWithin(dir, memberDir)
				if !ok || rel == "" {
					continue
				}
				okMatch, supported := MatchWorkspacePattern(pattern, rel)
				if !supported {
					addWarning("unsupported npm workspace pattern " + pattern + " in " + manifest)
					continue
				}
				if !okMatch {
					continue
				}
				mm, mmOK := parseNPM(fileInDir(memberDir, "package.json"))
				if !mmOK {
					continue
				}
				comp := buildNPMComponent(memberDir, fileInDir(memberDir, "package.json"), mm.Name, firstNonEmpty(mm.Main, parseBinPath(mm.Bin)), mm.Deps, mm.DevDeps, hasFile, read)
				comp.WorkspaceKind = "npm"
				comp.WorkspaceRoot = dir
				comp.WorkspaceMember = rel
				comp.Lockfile, comp.LockRoot = resolveNPMLock(dir, memberDir, hasFile)
				components = append(components, comp)
				consumed[fileInDir(memberDir, "package.json")] = true
				matched[memberDir] = true
			}
		}
		// Root workspace package is runnable only when it declares a binary or non-private main entry.
		if !m.Private && (m.Main != "" || len(m.Bin) > 0) {
			comp := buildNPMComponent(dir, manifest, m.Name, firstNonEmpty(m.Main, parseBinPath(m.Bin)), m.Deps, m.DevDeps, hasFile, read)
			comp.WorkspaceKind = "npm"
			comp.WorkspaceRoot = dir
			comp.Lockfile, comp.LockRoot = resolveNPMLock(dir, dir, hasFile)
			components = append(components, comp)
			consumed[manifest] = true
		}
	}
	// 2. Flat Node packages not consumed by a workspace.
	for _, dir := range packageDirs {
		manifest := fileInDir(dir, "package.json")
		if consumed[manifest] || npmWorkspaceRoots[dir] {
			continue
		}
		m, ok := parseNPM(manifest)
		if !ok {
			continue
		}
		comp := buildNPMComponent(dir, manifest, m.Name, firstNonEmpty(m.Main, parseBinPath(m.Bin)), m.Deps, m.DevDeps, hasFile, read)
		comp.Lockfile, comp.LockRoot = resolveNPMLock(dir, dir, hasFile)
		components = append(components, comp)
		consumed[manifest] = true
	}

	// 3. Cargo workspaces and crates.
	cargoDirs := []string{}
	for _, p := range paths {
		if path.Base(p) == "Cargo.toml" {
			cargoDirs = append(cargoDirs, parentDir(p))
		}
	}
	sort.Strings(cargoDirs)
	type cargoDoc struct {
		Package struct {
			Name string `toml:"name"`
		} `toml:"package"`
		Workspace struct {
			Members []string `toml:"members"`
		} `toml:"workspace"`
		Lib struct {
			Name string `toml:"name"`
		} `toml:"lib"`
	}
	parseCargo := func(manifest string) (cargoDoc, bool) {
		raw, ok := read(manifest)
		if !ok {
			return cargoDoc{}, false
		}
		var doc cargoDoc
		if _, err := toml.Decode(string(raw), &doc); err != nil {
			addWarning("invalid Cargo.toml: " + manifest)
			return cargoDoc{}, false
		}
		return doc, true
	}
	cargoWorkspaceRoots := map[string]bool{}
	for _, dir := range cargoDirs {
		manifest := fileInDir(dir, "Cargo.toml")
		doc, ok := parseCargo(manifest)
		if !ok || len(doc.Workspace.Members) == 0 {
			continue
		}
		cargoWorkspaceRoots[dir] = true
		for _, pattern := range doc.Workspace.Members {
			normalized := strings.Trim(strings.TrimSpace(strings.ReplaceAll(pattern, `\`, "/")), "/")
			for _, memberDir := range cargoDirs {
				if memberDir == dir || consumed[fileInDir(memberDir, "Cargo.toml")] {
					continue
				}
				rel, ok := relWithin(dir, memberDir)
				if !ok || rel == "" {
					continue
				}
				matched, supported := MatchWorkspacePattern(normalized, rel)
				if !supported {
					addWarning("unsupported Cargo workspace member pattern " + pattern + " in " + manifest)
					continue
				}
				if !matched && rel != normalized {
					continue
				}
				mm, mmOK := parseCargo(fileInDir(memberDir, "Cargo.toml"))
				if !mmOK {
					continue
				}
				comp := buildRustComponent(memberDir, fileInDir(memberDir, "Cargo.toml"), mm.Package.Name, hasFile)
				comp.WorkspaceKind = "cargo"
				comp.WorkspaceRoot = dir
				comp.WorkspaceMember = rel
				comp.Lockfile, comp.LockRoot = resolveCargoLock(dir, memberDir, hasFile)
				components = append(components, comp)
				consumed[fileInDir(memberDir, "Cargo.toml")] = true
			}
		}
		if doc.Package.Name != "" {
			comp := buildRustComponent(dir, manifest, doc.Package.Name, hasFile)
			comp.WorkspaceKind = "cargo"
			comp.WorkspaceRoot = dir
			comp.Lockfile, comp.LockRoot = resolveCargoLock(dir, dir, hasFile)
			components = append(components, comp)
			consumed[manifest] = true
		}
		for _, pattern := range doc.Workspace.Members {
			if strings.ContainsAny(pattern, "*?[]{}") || strings.HasPrefix(pattern, "!") {
				continue
			}
			normalized := strings.Trim(strings.TrimSpace(strings.ReplaceAll(pattern, `\`, "/")), "/")
			if _, err := NormalizeRelPath(normalized); err != nil || normalized == "" {
				addWarning("invalid Cargo workspace member path " + pattern + " in " + manifest)
				continue
			}
			if !hasFile(fileInDir(joinRepo(dir, normalized), "Cargo.toml")) {
				addWarning("Cargo workspace member " + pattern + " in " + manifest + " has no Cargo.toml")
			}
		}
	}
	for _, dir := range cargoDirs {
		manifest := fileInDir(dir, "Cargo.toml")
		if consumed[manifest] || cargoWorkspaceRoots[dir] {
			continue
		}
		doc, ok := parseCargo(manifest)
		if !ok {
			continue
		}
		comp := buildRustComponent(dir, manifest, doc.Package.Name, hasFile)
		comp.Lockfile, comp.LockRoot = resolveCargoLock(dir, dir, hasFile)
		components = append(components, comp)
		consumed[manifest] = true
	}

	// 4. Go modules and go.work.
	hasGoWork := hasFile("go.work")
	goWorkInfo, goWorkMembers := parseGoWork(paths, read, addWarning)
	if hasGoWork || goWorkInfo != nil {
		proj.GoWorkspace = goWorkInfo
		if goWorkInfo != nil && goWorkInfo.Valid {
			proj.WorkspaceKind = "go_work"
		}
	}
	goWorkUsed := map[string]bool{}
	for _, memberDir := range goWorkMembers {
		goWorkUsed[memberDir] = true
	}
	for _, p := range paths {
		if path.Base(p) != "go.mod" {
			continue
		}
		dir := parentDir(p)
		rawMod, _ := read(p)
		moduleName := parseGoModuleName(rawMod)
		comp := buildGoComponent(dir, p, moduleName, hasFile)
		if hasGoWork && goWorkInfo != nil && goWorkInfo.Valid {
			if goWorkUsed[dir] {
				comp.WorkspaceKind = "go.work"
				comp.WorkspaceRoot = ""
			}
		}
		if hasFile(fileInDir(dir, "go.sum")) || dir == "" && hasFile("go.sum") {
			comp.Lockfile = fileInDir(dir, "go.sum")
			comp.LockRoot = dir
		}
		components = append(components, comp)
		consumed[p] = true
	}

	if len(components) == 0 && len(paths) > 0 {
		addWarning("no recognized Go, Rust, or Node.js/TypeScript manifest found")
	}
	components = sortComponents(components, addWarning)
	// Assign stable IDs after sorting.
	usedIDs := map[string]bool{}
	for i := range components {
		base := components[i].Root
		if base == "" {
			base = "root"
		}
		id := base
		if usedIDs[id] {
			lang := components[i].Language
			if lang == "" {
				lang = "multi"
			}
			id = base + "[" + lang + "]"
		}
		for n := 2; usedIDs[id]; n++ {
			id = fmt.Sprintf("%s#%d", base, n)
		}
		components[i].ID = id
		usedIDs[id] = true
	}
	proj.Components = components
	if len(components) > 0 {
		kinds := map[string]bool{}
		standalone := false
		for _, c := range components {
			if c.WorkspaceKind != "" {
				kinds[c.WorkspaceKind] = true
			} else {
				standalone = true
			}
		}
		switch {
		case len(kinds) > 1 || (len(kinds) > 0 && standalone):
			proj.WorkspaceKind = "mixed"
		case kinds["npm"]:
			proj.WorkspaceKind = "npm_workspaces"
		case kinds["cargo"]:
			proj.WorkspaceKind = "cargo_workspace"
		case kinds["go.work"]:
			proj.WorkspaceKind = "go_work"
		default:
			proj.WorkspaceKind = "flat"
		}
	}
	for w := range warnings {
		proj.Warnings = append(proj.Warnings, w)
	}
	sort.Strings(proj.Warnings)
	return proj, nil
}

func parentDir(p string) string {
	d := path.Dir(p)
	if d == "." {
		return ""
	}
	return d
}

func relWithin(rootDir, childDir string) (string, bool) {
	if rootDir == "" {
		if childDir == "" {
			return "", true
		}
		return childDir, true
	}
	prefix := rootDir + "/"
	if strings.HasPrefix(childDir, prefix) {
		return strings.TrimPrefix(childDir, prefix), true
	}
	return "", false
}

func joinRepo(dir, rel string) string {
	if dir == "" {
		return rel
	}
	if rel == "" {
		return dir
	}
	return dir + "/" + rel
}

func sortComponents(components []Component, addWarning func(string)) []Component {
	sort.SliceStable(components, func(i, j int) bool {
		if components[i].Root != components[j].Root {
			return components[i].Root < components[j].Root
		}
		return components[i].Manifest < components[j].Manifest
	})
	seen := map[string]bool{}
	out := make([]Component, 0, len(components))
	for _, c := range components {
		key := c.Manifest + "|" + c.Language
		if seen[key] {
			addWarning("duplicate component manifest skipped: " + c.Manifest)
			continue
		}
		seen[key] = true
		out = append(out, c)
	}
	return out
}

func resolveNPMLock(workspaceRoot, memberDir string, hasFile func(string) bool) (string, string) {
	member := func() (string, string) {
		for _, name := range []string{"npm-shrinkwrap.json", "package-lock.json"} {
			p := joinRepo(memberDir, name)
			if hasFile(p) {
				return p, memberDir
			}
		}
		return "", ""
	}
	if memberDir != workspaceRoot {
		if p, d := member(); p != "" {
			return p, d
		}
	}
	for _, name := range []string{"npm-shrinkwrap.json", "package-lock.json"} {
		p := joinRepo(workspaceRoot, name)
		if hasFile(p) {
			return p, workspaceRoot
		}
	}
	if memberDir == workspaceRoot {
		if p, d := member(); p != "" {
			return p, d
		}
	}
	return "", ""
}

func resolveCargoLock(workspaceRoot, memberDir string, hasFile func(string) bool) (string, string) {
	if memberDir != workspaceRoot {
		if p := joinRepo(memberDir, "Cargo.lock"); hasFile(p) {
			return p, memberDir
		}
	}
	if p := joinRepo(workspaceRoot, "Cargo.lock"); hasFile(p) {
		return p, workspaceRoot
	}
	if memberDir == workspaceRoot {
		if p := joinRepo(memberDir, "Cargo.lock"); hasFile(p) {
			return p, memberDir
		}
	}
	return "", ""
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func parseBinPath(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var obj map[string]string
	if json.Unmarshal(raw, &obj) == nil {
		keys := make([]string, 0, len(obj))
		for k := range obj {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		if len(keys) > 0 {
			return obj[keys[0]]
		}
	}
	return ""
}

func buildNPMComponent(dir, manifest, name, main string, deps, devDeps map[string]string, hasFile func(string) bool, read func(string) ([]byte, bool)) Component {
	lang := "node"
	hasTS := hasFile(joinRepo(dir, "tsconfig.json"))
	if _, ok := deps["typescript"]; ok {
		hasTS = true
	}
	if _, ok := devDeps["typescript"]; ok {
		hasTS = true
	}
	if !hasTS {
		for _, p := range []string{"src/main.ts", "src/main.tsx", "src/index.ts", "src/index.tsx", "src/App.tsx"} {
			if hasFile(joinRepo(dir, p)) {
				hasTS = true
				break
			}
		}
	}
	if hasTS {
		lang = "typescript"
	}
	comp := Component{Root: dir, TaskWorkDir: dir, Language: lang, Kind: "unknown", Name: name, Manifest: manifest}
	comp.Kind, comp.Entrypoint = inferNodeKind(dir, main, hasFile)
	return comp
}

func inferNodeKind(dir, main string, hasFile func(string) bool) (string, string) {
	entry := ""
	candidates := []string{}
	if main != "" {
		if clean, err := NormalizeRelPath(main); err == nil && clean != "" {
			candidates = append(candidates, clean)
		}
	}
	candidates = append(candidates,
		"src/main.tsx", "src/main.ts", "src/main.jsx", "src/main.js",
		"src/server.ts", "src/server.js", "src/server.mjs", "src/api.mjs", "src/web.mjs",
		"src/index.mjs", "src/index.ts", "src/index.tsx", "src/index.js", "src/worker.mjs",
		"server.mjs", "index.mjs", "index.js", "src/app/page.tsx", "src/app/page.js", "app/page.tsx", "app/page.js",
	)
	for _, c := range candidates {
		if hasFile(joinRepo(dir, c)) {
			entry = joinRepo(dir, c)
			break
		}
	}
	kind := "app"
	lowerDir := strings.ToLower(dir)
	lowerName := strings.ToLower(path.Base(dir))
	switch {
	case strings.Contains(lowerDir, "cli") || strings.Contains(lowerName, "cli"):
		kind = "cli"
	case strings.Contains(lowerDir, "worker"):
		kind = "worker"
	case strings.Contains(lowerDir, "api") || strings.Contains(lowerDir, "backend") || strings.Contains(lowerDir, "server"):
		kind = "api"
	case strings.Contains(lowerDir, "web") || strings.Contains(lowerDir, "frontend"):
		kind = "web"
	}
	return kind, entry
}

func buildRustComponent(dir, manifest, name string, hasFile func(string) bool) Component {
	kind := "library"
	entry := ""
	for _, cand := range []string{"src/main.rs", "apps/" + path.Base(dir) + "/src/main.rs"} {
		if hasFile(joinRepo(dir, cand)) {
			kind = "app"
			entry = joinRepo(dir, cand)
			break
		}
	}
	return Component{Root: dir, TaskWorkDir: dir, Language: "rust", Kind: kind, Name: name, Manifest: manifest, Entrypoint: entry}
}

func buildGoComponent(dir, manifest, moduleName string, hasFile func(string) bool) Component {
	kind := "library"
	entry := ""
	if hasFile(joinRepo(dir, "main.go")) {
		kind = "app"
		entry = joinRepo(dir, "main.go")
	} else {
		// Prefer a deterministic cmd/<name>/main.go entrypoint.
		var candidates []string
		// The caller has no full path list here, so check known conventional command dirs via hasFile on the caller-supplied closure only;
		// buildGoComponent receives hasFile which can test arbitrary paths, so probe common names.
		for _, name := range []string{"app", "api", "server", "cli", "worker"} {
			if hasFile(joinRepo(dir, "cmd/"+name+"/main.go")) {
				candidates = append(candidates, "cmd/"+name+"/main.go")
			}
		}
		if len(candidates) > 0 {
			sort.Strings(candidates)
			kind = "app"
			entry = joinRepo(dir, candidates[0])
		}
	}
	lower := strings.ToLower(dir)
	if strings.Contains(lower, "api") || strings.Contains(lower, "backend") {
		kind = "api"
	} else if strings.Contains(lower, "cli") {
		kind = "cli"
	} else if strings.Contains(lower, "worker") {
		kind = "worker"
	}
	return Component{Root: dir, TaskWorkDir: dir, Language: "go", Kind: kind, Name: moduleName, Manifest: manifest, Entrypoint: entry}
}

// MatchWorkspacePattern supports bounded literal segments plus path.Match wildcards.
// Negated patterns, recursive globs, braces, absolute paths, and traversal are unsupported.
func MatchWorkspacePattern(pattern, rel string) (matched bool, supported bool) {
	pattern = strings.Trim(strings.TrimSpace(strings.ReplaceAll(pattern, `\`, "/")), "/")
	rel = strings.Trim(rel, "/")
	if pattern == "" || rel == "" {
		return false, true
	}
	if strings.HasPrefix(pattern, "!") || strings.Contains(pattern, "**") || strings.Contains(pattern, "{") {
		return false, false
	}
	if strings.HasPrefix(pattern, "/") || strings.Contains(pattern, "..") || strings.Contains(pattern, ":") {
		return false, false
	}
	pSegs := strings.Split(pattern, "/")
	rSegs := strings.Split(rel, "/")
	if len(pSegs) != len(rSegs) {
		return false, true
	}
	for i := range pSegs {
		ok, err := path.Match(pSegs[i], rSegs[i])
		if err != nil {
			return false, false
		}
		if !ok {
			return false, true
		}
	}
	return true, true
}

// DiscoverFromDir walks a checked-out repository directory with bounded traversal,
// ignoring caches/vendor/generated trees and rejecting symlink escapes.
func DiscoverFromDir(root string, revision int64, treeDigest string) (Project, error) {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return Project{}, err
	}
	realRoot, err := filepath.EvalSymlinks(rootAbs)
	if err != nil {
		return Project{}, err
	}
	var paths []string
	const maxVisited = 50000
	visited := 0
	err = filepath.WalkDir(realRoot, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		visited++
		if visited > maxVisited {
			return errors.New("repository traversal bound exceeded")
		}
		rel, rErr := filepath.Rel(realRoot, p)
		if rErr != nil {
			return rErr
		}
		if rel == "." {
			return nil
		}
		slash := filepath.ToSlash(rel)
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() {
			if excludedDirSegments[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() {
			paths = append(paths, slash)
		}
		return nil
	})
	if err != nil {
		return Project{}, err
	}
	return Discover(FileSource{
		Paths: paths,
		Read: func(rel string) ([]byte, bool) {
			clean, err := NormalizeRelPath(rel)
			if err != nil {
				return nil, false
			}
			b, err := os.ReadFile(filepath.Join(realRoot, filepath.FromSlash(clean)))
			if err != nil {
				return nil, false
			}
			return b, true
		},
	}, revision, treeDigest)
}
