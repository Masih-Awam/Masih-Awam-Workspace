package skills

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

const (
	installManifestFile = ".mawam-skills-manifest.json"
	maxBundleFileBytes  = 1 * 1024 * 1024
	maxBundleTotalBytes = 16 * 1024 * 1024
)

// InstallManifest records managed files installed by InstallBundle so future updates
// remove obsolete managed files without touching user-authored files.
type InstallManifest struct {
	BundleDigest string            `json:"bundleDigest"`
	Files        map[string]string `json:"files"` // relPath -> sha256
}

// InstallResult summarizes an atomic install/update operation.
type InstallResult struct {
	BundleDigest string   `json:"bundleDigest"`
	Installed    []string `json:"installed"`
	Removed      []string `json:"removed,omitempty"`
	RolledBack   bool     `json:"rolledBack"`
}

// InstallBundle verifies bundleBytes against expectedDigest (when non-empty),
// safely extracts all regular files (rejecting traversal, absolute paths, symlinks),
// removes obsolete previously managed files, and rolls back on failure.
func InstallBundle(bundleBytes []byte, expectedDigest, targetDir string) (InstallResult, error) {
	sum := sha256.Sum256(bundleBytes)
	actualDigest := hex.EncodeToString(sum[:])
	if strings.TrimSpace(expectedDigest) != "" && actualDigest != strings.TrimSpace(expectedDigest) {
		return InstallResult{}, fmt.Errorf("bundle digest mismatch: got %s, want %s", actualDigest, expectedDigest)
	}

	extracted, err := extractSafeTarGz(bundleBytes)
	if err != nil {
		return InstallResult{}, err
	}
	if _, hasConst := extracted["engineering-constitution/SKILL.md"]; !hasConst {
		return InstallResult{}, errors.New("bundle missing required engineering-constitution/SKILL.md")
	}

	if err := os.MkdirAll(targetDir, 0o750); err != nil {
		return InstallResult{}, err
	}

	var prevManifest InstallManifest
	if raw, rErr := os.ReadFile(filepath.Join(targetDir, installManifestFile)); rErr == nil {
		_ = json.Unmarshal(raw, &prevManifest)
	}

	// Backup existing managed/overlapping files in memory for atomic rollback.
	backups := map[string][]byte{}
	backupExisted := map[string]bool{}
	backupFile := func(rel string) {
		if _, seen := backupExisted[rel]; seen {
			return
		}
		abs := filepath.Join(targetDir, filepath.FromSlash(rel))
		if data, rErr := os.ReadFile(abs); rErr == nil {
			backups[rel] = data
			backupExisted[rel] = true
		} else {
			backupExisted[rel] = false
		}
	}
	backupFile(installManifestFile)
	for rel := range extracted {
		backupFile(rel)
	}
	for rel := range prevManifest.Files {
		backupFile(rel)
	}

	rollback := func() {
		for rel, existed := range backupExisted {
			abs := filepath.Join(targetDir, filepath.FromSlash(rel))
			if !existed {
				_ = os.Remove(abs)
				continue
			}
			_ = os.MkdirAll(filepath.Dir(abs), 0o750)
			_ = os.WriteFile(abs, backups[rel], 0o644)
		}
	}

	newManifest := InstallManifest{
		BundleDigest: actualDigest,
		Files:        make(map[string]string, len(extracted)),
	}
	installed := make([]string, 0, len(extracted))
	for rel, data := range extracted {
		abs := filepath.Join(targetDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o750); err != nil {
			rollback()
			return InstallResult{RolledBack: true}, err
		}
		if err := os.WriteFile(abs, data, 0o644); err != nil {
			rollback()
			return InstallResult{RolledBack: true}, err
		}
		fSum := sha256.Sum256(data)
		newManifest.Files[rel] = hex.EncodeToString(fSum[:])
		installed = append(installed, rel)
	}
	sort.Strings(installed)

	var removed []string
	for oldRel := range prevManifest.Files {
		if _, keep := extracted[oldRel]; keep {
			continue
		}
		abs := filepath.Join(targetDir, filepath.FromSlash(oldRel))
		if err := os.Remove(abs); err != nil && !errors.Is(err, os.ErrNotExist) {
			rollback()
			return InstallResult{RolledBack: true}, err
		}
		removed = append(removed, oldRel)
	}
	sort.Strings(removed)

	manBytes, _ := json.MarshalIndent(newManifest, "", "  ")
	if err := os.WriteFile(filepath.Join(targetDir, installManifestFile), manBytes, 0o644); err != nil {
		rollback()
		return InstallResult{RolledBack: true}, err
	}

	return InstallResult{
		BundleDigest: actualDigest,
		Installed:    installed,
		Removed:      removed,
	}, nil
}

func extractSafeTarGz(bundleBytes []byte) (map[string][]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(bundleBytes))
	if err != nil {
		return nil, fmt.Errorf("invalid gzip bundle: %w", err)
	}
	defer func() { _ = gz.Close() }()

	tr := tar.NewReader(gz)
	files := map[string][]byte{}
	var totalBytes int64
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("corrupt tar bundle: %w", err)
		}
		if hdr.Typeflag == tar.TypeDir {
			continue
		}
		if hdr.Typeflag != tar.TypeReg && hdr.Typeflag != tar.TypeRegA {
			return nil, fmt.Errorf("unsafe tar entry type %v for %q", hdr.Typeflag, hdr.Name)
		}
		clean := path.Clean(strings.TrimPrefix(hdr.Name, "./"))
		if clean == "." || strings.HasPrefix(clean, "/") || strings.Contains(clean, "\\") || !fs.ValidPath(clean) {
			return nil, fmt.Errorf("unsafe tar path %q", hdr.Name)
		}
		if hdr.Size < 0 || hdr.Size > maxBundleFileBytes {
			return nil, fmt.Errorf("tar entry %q exceeds max size", clean)
		}
		totalBytes += hdr.Size
		if totalBytes > maxBundleTotalBytes {
			return nil, errors.New("tar bundle exceeds maximum total extracted size")
		}
		data, err := io.ReadAll(io.LimitReader(tr, maxBundleFileBytes+1))
		if err != nil {
			return nil, err
		}
		if int64(len(data)) > maxBundleFileBytes {
			return nil, fmt.Errorf("tar entry %q exceeded limit", clean)
		}
		files[clean] = data
	}
	return files, nil
}
