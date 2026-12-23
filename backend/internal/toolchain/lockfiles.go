package toolchain

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

//go:embed lockfiles/*.package-lock.json
var embeddedLockfiles embed.FS

var (
	// ErrLockfileNotFound indicates no reviewed lockfile is shipped for the requested profile combination.
	ErrLockfileNotFound = errors.New("reviewed toolchain lockfile not found")
	// ErrLockfileMismatch indicates a lockfile does not match the target package.json manifest.
	ErrLockfileMismatch = errors.New("toolchain lockfile does not match package.json")
)

// LockfileKey returns the canonical lockfile identifier for a set of optional nodejs dependency profiles.
func LockfileKey(profiles []string) (string, error) {
	norm, err := NormalizeProfiles(profiles)
	if err != nil {
		return "", err
	}
	if len(norm) == 0 {
		return "core", nil
	}
	return strings.Join(norm, "-"), nil
}

// LockfileForProfiles returns the embedded reviewed npm v3 package-lock.json bytes
// for the requested nodejs dependency profile combination (MA-12).
func LockfileForProfiles(profiles []string) ([]byte, error) {
	key, err := LockfileKey(profiles)
	if err != nil {
		return nil, err
	}
	data, err := embeddedLockfiles.ReadFile("lockfiles/" + key + ".package-lock.json")
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrLockfileNotFound, key)
	}
	return data, nil
}

// VerifyLockfileMatchesPackageJSON verifies that lockJSON is a valid npm v3 lockfile whose
// root dependencies and resolved node_modules entries match pkgJSON exactly.
func VerifyLockfileMatchesPackageJSON(pkgJSON, lockJSON []byte) error {
	var pkg struct {
		Name         string            `json:"name"`
		Dependencies map[string]string `json:"dependencies"`
	}
	if err := json.Unmarshal(pkgJSON, &pkg); err != nil {
		return fmt.Errorf("%w: invalid package.json: %v", ErrLockfileMismatch, err)
	}

	var lock struct {
		Name            string `json:"name"`
		LockfileVersion int    `json:"lockfileVersion"`
		Packages        map[string]struct {
			Version      string            `json:"version"`
			Resolved     string            `json:"resolved"`
			Integrity    string            `json:"integrity"`
			Dependencies map[string]string `json:"dependencies"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(lockJSON, &lock); err != nil {
		return fmt.Errorf("%w: invalid package-lock.json: %v", ErrLockfileMismatch, err)
	}
	if lock.LockfileVersion < 3 {
		return fmt.Errorf("%w: unsupported lockfileVersion %d (need >= 3)", ErrLockfileMismatch, lock.LockfileVersion)
	}
	root, ok := lock.Packages[""]
	if !ok {
		return fmt.Errorf("%w: missing root package entry", ErrLockfileMismatch)
	}
	if len(root.Dependencies) != len(pkg.Dependencies) {
		return fmt.Errorf("%w: dependency count mismatch (lockfile=%d, package.json=%d)", ErrLockfileMismatch, len(root.Dependencies), len(pkg.Dependencies))
	}
	for name, wantVer := range pkg.Dependencies {
		gotVer, exists := root.Dependencies[name]
		if !exists || gotVer != wantVer {
			return fmt.Errorf("%w: root dependency %q version mismatch (lockfile=%q, package.json=%q)", ErrLockfileMismatch, name, gotVer, wantVer)
		}
		entry, ok := lock.Packages["node_modules/"+name]
		if !ok {
			return fmt.Errorf("%w: missing resolved entry for node_modules/%s", ErrLockfileMismatch, name)
		}
		if entry.Version != wantVer {
			return fmt.Errorf("%w: resolved version mismatch for %q (lockfile=%q, want=%q)", ErrLockfileMismatch, name, entry.Version, wantVer)
		}
		if strings.TrimSpace(entry.Integrity) == "" {
			return fmt.Errorf("%w: missing integrity hash for %q", ErrLockfileMismatch, name)
		}
	}
	return nil
}
