package projectdeps

import (
	"path"
	"sort"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

var excludedDirSegments = map[string]bool{
	"node_modules": true, "vendor": true, "target": true, "dist": true, "build": true,
	".git": true, ".revisions": true, ".cache": true, "__pycache__": true, ".next": true,
	".turbo": true, "coverage": true, ".venv": true, "venv": true,
}

type discoveredFile struct {
	path   string
	dir    string
	base   string
	size   int64
	sha256 string
}

type discovery struct {
	npmManifests        map[string]discoveredFile
	npmLocks            map[string]discoveredFile
	npmUnsupportedLocks map[string]string
	cargoTomls          map[string]discoveredFile
	cargoLocks          map[string]discoveredFile
	goMods              map[string]discoveredFile
	goSums              map[string]discoveredFile
	goWorks             map[string]discoveredFile
	unsupported         map[string]discoveredFile
	unsupportedKind     map[string]string
}

func newDiscovery() *discovery {
	return &discovery{
		npmManifests:        map[string]discoveredFile{},
		npmLocks:            map[string]discoveredFile{},
		npmUnsupportedLocks: map[string]string{},
		cargoTomls:          map[string]discoveredFile{},
		cargoLocks:          map[string]discoveredFile{},
		goMods:              map[string]discoveredFile{},
		goSums:              map[string]discoveredFile{},
		goWorks:             map[string]discoveredFile{},
		unsupported:         map[string]discoveredFile{},
		unsupportedKind:     map[string]string{},
	}
}

func discoverTree(files []sourcefiles.FileEntry) *discovery {
	d := newDiscovery()
	for _, f := range files {
		if f.Binary {
			continue
		}
		p := path.Clean(strings.ReplaceAll(f.Path, `\`, "/"))
		if p == "." || strings.HasPrefix(p, "../") || strings.HasPrefix(p, "/") {
			continue
		}
		if hasExcludedSegment(p) {
			continue
		}
		dir := path.Dir(p)
		if dir == "." {
			dir = ""
		}
		base := path.Base(p)
		df := discoveredFile{path: p, dir: dir, base: base, size: f.Size, sha256: f.SHA256}
		switch base {
		case "package.json":
			d.npmManifests[dir] = df
		case "package-lock.json":
			existing, has := d.npmLocks[dir]
			if !has || (existing.base != "npm-shrinkwrap.json") {
				d.npmLocks[dir] = df
			}
		case "npm-shrinkwrap.json":
			d.npmLocks[dir] = df
		case "pnpm-lock.yaml", "pnpm-lock.yml":
			d.npmUnsupportedLocks[dir] = base
		case "yarn.lock":
			d.npmUnsupportedLocks[dir] = base
		case "bun.lock", "bun.lockb":
			d.npmUnsupportedLocks[dir] = base
		case "Cargo.toml":
			d.cargoTomls[dir] = df
		case "Cargo.lock":
			d.cargoLocks[dir] = df
		case "go.mod":
			d.goMods[dir] = df
		case "go.sum":
			d.goSums[dir] = df
		case "go.work":
			d.goWorks[dir] = df
		case "requirements.txt", "pyproject.toml", "Pipfile", "setup.py":
			d.unsupported[dir+"/"+base] = df
			d.unsupportedKind[dir+"/"+base] = "python"
		case "pom.xml":
			d.unsupported[dir+"/"+base] = df
			d.unsupportedKind[dir+"/"+base] = "maven"
		case "build.gradle", "build.gradle.kts":
			d.unsupported[dir+"/"+base] = df
			d.unsupportedKind[dir+"/"+base] = "gradle"
		case "composer.json":
			d.unsupported[dir+"/"+base] = df
			d.unsupportedKind[dir+"/"+base] = "composer"
		case "Gemfile":
			d.unsupported[dir+"/"+base] = df
			d.unsupportedKind[dir+"/"+base] = "bundler"
		case "mix.exs":
			d.unsupported[dir+"/"+base] = df
			d.unsupportedKind[dir+"/"+base] = "mix"
		case "Package.swift":
			d.unsupported[dir+"/"+base] = df
			d.unsupportedKind[dir+"/"+base] = "swiftpm"
		case "pubspec.yaml":
			d.unsupported[dir+"/"+base] = df
			d.unsupportedKind[dir+"/"+base] = "pub"
		}
	}
	return d
}

func (d *discovery) allDirs() []string {
	set := map[string]bool{}
	for k := range d.npmManifests {
		set[k] = true
	}
	for k := range d.cargoTomls {
		set[k] = true
	}
	for k := range d.goMods {
		set[k] = true
	}
	for k := range d.unsupported {
		set[k] = true
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func hasExcludedSegment(p string) bool {
	for _, seg := range strings.Split(p, "/") {
		if excludedDirSegments[seg] {
			return true
		}
	}
	return false
}

func joinRel(dir, base string) string {
	if dir == "" {
		return base
	}
	return dir + "/" + base
}

func relWithin(rootDir, childDir string) (string, bool) {
	if rootDir == "" {
		if childDir == "" {
			return "", false
		}
		return childDir, true
	}
	prefix := rootDir + "/"
	if strings.HasPrefix(childDir, prefix) {
		return strings.TrimPrefix(childDir, prefix), true
	}
	return "", false
}

// matchWorkspacePattern supports bounded literal segments plus path.Match wildcards.
// Negated patterns (!...) and recursive globs (**) are reported as unsupported.
func matchWorkspacePattern(pattern, rel string) (matched bool, supported bool) {
	pattern = strings.Trim(strings.TrimSpace(strings.ReplaceAll(pattern, `\`, "/")), "/")
	rel = strings.Trim(rel, "/")
	if pattern == "" || rel == "" {
		return false, true
	}
	if strings.HasPrefix(pattern, "!") || strings.Contains(pattern, "**") || strings.Contains(pattern, "{") {
		return false, false
	}
	if strings.HasPrefix(pattern, "/") || strings.Contains(pattern, "..") {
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

func dirRootLabel(dir string) string {
	if dir == "" {
		return "root"
	}
	return dir
}

func findLine(content, needle string) int {
	if needle == "" {
		return 0
	}
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		if strings.Contains(line, needle) {
			return i + 1
		}
	}
	return 0
}

func uniqueSortedStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, v := range in {
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}
