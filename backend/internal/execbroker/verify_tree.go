package execbroker

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type discoveredTree struct {
	Languages           map[string]bool
	NestedManifestPaths []string
	GoMods              []string
	GoSums              map[string]bool
	PackageJSONs        []string
	NodeLockDirs        map[string]bool
	CargoTomls          []string
	CargoLocks          map[string]bool
	JSFiles             []string
	JSSourceFiles       []string
	TSFiles             []string
	RustFiles           []string
	GoFiles             []string
}

func scanWorkDirTree(workDir string) (discoveredTree, error) {
	dt := discoveredTree{
		Languages:    map[string]bool{},
		GoSums:       map[string]bool{},
		NodeLockDirs: map[string]bool{},
		CargoLocks:   map[string]bool{},
	}
	err := filepath.WalkDir(workDir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, rErr := filepath.Rel(workDir, p)
		if rErr != nil {
			return rErr
		}
		slash := filepath.ToSlash(rel)
		if d.IsDir() {
			if slash == "." {
				return nil
			}
			base := d.Name()
			if base == ".git" || base == ".mawam" || base == "node_modules" || base == "target" || base == ".venv" || base == ".execbroker" {
				return filepath.SkipDir
			}
			return nil
		}
		base := d.Name()
		dir := filepath.ToSlash(filepath.Dir(slash))
		switch base {
		case "go.mod":
			dt.Languages["go"] = true
			dt.NestedManifestPaths = append(dt.NestedManifestPaths, slash)
			dt.GoMods = append(dt.GoMods, slash)
		case "go.sum":
			dt.NestedManifestPaths = append(dt.NestedManifestPaths, slash)
			dt.GoSums[dir] = true
		case "package.json":
			dt.NestedManifestPaths = append(dt.NestedManifestPaths, slash)
			dt.PackageJSONs = append(dt.PackageJSONs, slash)
		case "package-lock.json", "pnpm-lock.yaml", "yarn.lock":
			dt.NestedManifestPaths = append(dt.NestedManifestPaths, slash)
			dt.NodeLockDirs[dir] = true
		case "Cargo.toml":
			dt.Languages["rust"] = true
			dt.NestedManifestPaths = append(dt.NestedManifestPaths, slash)
			dt.CargoTomls = append(dt.CargoTomls, slash)
		case "Cargo.lock":
			dt.NestedManifestPaths = append(dt.NestedManifestPaths, slash)
			dt.CargoLocks[dir] = true
		case "mawam.workspace.json", "go.work", "go.work.sum":
			dt.NestedManifestPaths = append(dt.NestedManifestPaths, slash)
		}
		ext := strings.ToLower(filepath.Ext(base))
		switch ext {
		case ".go":
			dt.Languages["go"] = true
			dt.GoFiles = append(dt.GoFiles, slash)
		case ".js", ".mjs", ".cjs":
			dt.Languages["node"] = true
			dt.JSFiles = append(dt.JSFiles, slash)
			if !isNodeTestFile(slash) {
				dt.JSSourceFiles = append(dt.JSSourceFiles, slash)
			}
		case ".ts", ".tsx":
			dt.Languages["typescript"] = true
			dt.TSFiles = append(dt.TSFiles, slash)
		case ".rs":
			dt.Languages["rust"] = true
			dt.RustFiles = append(dt.RustFiles, slash)
		}
		return nil
	})
	sort.Strings(dt.NestedManifestPaths)
	sort.Strings(dt.GoMods)
	sort.Strings(dt.PackageJSONs)
	sort.Strings(dt.JSFiles)
	sort.Strings(dt.JSSourceFiles)
	return dt, err
}

func isNodeTestFile(slash string) bool {
	low := strings.ToLower(slash)
	return strings.HasSuffix(low, ".test.js") ||
		strings.HasSuffix(low, ".test.mjs") ||
		strings.HasSuffix(low, ".test.cjs") ||
		strings.Contains(low, "/test/") ||
		strings.HasPrefix(low, "test/")
}

func computeManifestsDigest(workDir string, manifestPaths []string) string {
	h := sha256.New()
	for _, rel := range manifestPaths {
		if raw, err := os.ReadFile(filepath.Join(workDir, filepath.FromSlash(rel))); err == nil {
			h.Write([]byte(rel))
			h.Write([]byte{0})
			h.Write(raw)
			h.Write([]byte{0})
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

func checkWorkDirSecurityHygiene(workDir string, dt discoveredTree) error {
	var foundSecret string
	var foundPattern string
	_ = filepath.WalkDir(workDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			base := d.Name()
			if base == ".git" || base == ".mawam" || base == "node_modules" || base == "target" || base == ".venv" || base == ".execbroker" {
				return filepath.SkipDir
			}
			return nil
		}
		base := strings.ToLower(d.Name())
		if base == ".env" || strings.HasPrefix(base, ".env.") || strings.HasSuffix(base, ".pem") || strings.HasSuffix(base, ".key") {
			foundSecret = d.Name()
			return errors.New("stop")
		}
		if info, iErr := d.Info(); iErr == nil && info.Size() <= 256*1024 {
			if raw, rErr := os.ReadFile(path); rErr == nil {
				txt := string(raw)
				for _, pat := range []string{"-----BEGIN RSA PRIVATE KEY-----", "-----BEGIN OPENSSH PRIVATE KEY-----", "-----BEGIN EC PRIVATE KEY-----", "ghp_", "github_pat_", "AKIA", "sk_live_"} {
					if strings.Contains(txt, pat) {
						foundPattern = d.Name()
						return errors.New("stop")
					}
				}
			}
		}
		return nil
	})
	if foundSecret != "" {
		return fmt.Errorf("secret file %q must not be committed in publishable source", foundSecret)
	}
	if foundPattern != "" {
		return fmt.Errorf("potential hardcoded secret or private key detected in %q", foundPattern)
	}
	for _, rel := range dt.CargoTomls {
		if raw, err := os.ReadFile(filepath.Join(workDir, filepath.FromSlash(rel))); err == nil {
			if reason := validateCargoTomlSemantic(string(raw)); reason != "" {
				return errors.New(reason)
			}
		}
	}
	return nil
}
