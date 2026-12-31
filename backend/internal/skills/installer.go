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

var (
	// ErrInvalidManifest indicates the previously recorded managed-file manifest is
	// corrupt, contains unsafe paths, or has invalid digests. Nothing is modified.
	ErrInvalidManifest = errors.New("invalid skills install manifest")
	// ErrInstallConflict indicates one or more bundle files would overwrite a
	// user-owned or user-modified file. Nothing is modified.
	ErrInstallConflict = errors.New("skills installation conflict; existing user files were preserved")
)

// InstallConflict describes a path that was preserved instead of overwritten.
type InstallConflict struct {
	Path   string `json:"path"`
	Kind   string `json:"kind"` // user_owned_collision | modified_managed_file | preserved_modified_obsolete | unsafe_existing_path
	Detail string `json:"detail,omitempty"`
}

// InstallManifest records managed files installed by InstallBundle so future updates
// remove obsolete managed files without touching user-authored files.
type InstallManifest struct {
	BundleDigest string            `json:"bundleDigest"`
	Files        map[string]string `json:"files"` // relPath -> sha256
}

// InstallResult summarizes an atomic install/update operation.
type InstallResult struct {
	BundleDigest string            `json:"bundleDigest"`
	Installed    []string          `json:"installed"`
	Removed      []string          `json:"removed,omitempty"`
	Preserved    []string          `json:"preserved,omitempty"`
	Conflicts    []InstallConflict `json:"conflicts,omitempty"`
	RolledBack   bool              `json:"rolledBack"`
}

// installerTestHook lets focused tests simulate an interrupted commit stage.
var installerTestHook func(stage string) error

// InstallBundle verifies bundleBytes against expectedDigest (when non-empty),
// safely extracts all regular files (rejecting traversal, absolute paths, symlinks,
// duplicate/case-fold collisions), validates the previous manifest, refuses to
// overwrite user-owned or user-modified files, removes only unchanged obsolete
// managed files, and commits atomically with rollback.
func InstallBundle(bundleBytes []byte, expectedDigest, targetDir string) (InstallResult, error) {
	sum := sha256.Sum256(bundleBytes)
	actualDigest := hex.EncodeToString(sum[:])
	if strings.TrimSpace(expectedDigest) != "" && !strings.EqualFold(actualDigest, strings.TrimSpace(expectedDigest)) {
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
	root, err := filepath.EvalSymlinks(targetDir)
	if err != nil {
		return InstallResult{}, err
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return InstallResult{}, err
	}

	prevManifest, prevExists, err := loadValidatedManifest(root)
	if err != nil {
		return InstallResult{}, err
	}

	// Preflight: reject symlink/non-regular components and user-owned or modified collisions
	// BEFORE modifying anything in targetDir.
	var conflicts []InstallConflict
	if err := checkNoSymlinkComponent(root, installManifestFile); err != nil {
		return InstallResult{}, err
	}
	newPaths := sortedKeys(extracted)
	for _, rel := range newPaths {
		if err := validateTargetParents(root, rel); err != nil {
			return InstallResult{}, err
		}
		exists, owned, conflictKind, conflictDetail, cErr := inspectExistingTarget(root, rel, prevManifest, prevExists)
		if cErr != nil {
			return InstallResult{}, cErr
		}
		if !exists {
			continue
		}
		if !owned {
			if conflictKind == "" {
				conflictKind = "user_owned_collision"
			}
			conflicts = append(conflicts, InstallConflict{Path: rel, Kind: conflictKind, Detail: conflictDetail})
		}
	}
	if len(conflicts) > 0 {
		sort.Slice(conflicts, func(i, j int) bool { return conflicts[i].Path < conflicts[j].Path })
		skipped := make([]string, 0, len(conflicts))
		for _, c := range conflicts {
			skipped = append(skipped, c.Path)
		}
		return InstallResult{
			BundleDigest: actualDigest,
			Conflicts:    conflicts,
			Preserved:    skipped,
		}, fmt.Errorf("%w: %s", ErrInstallConflict, strings.Join(skipped, ", "))
	}

	// Determine obsolete managed files (present in previous manifest, absent from new bundle).
	var removals, preserved []string
	var unresolvedConflicts []InstallConflict
	if prevExists {
		for _, oldRel := range sortedKeys(prevManifest.Files) {
			if _, keep := extracted[oldRel]; keep {
				continue
			}
			if err := validateTargetParents(root, oldRel); err != nil {
				return InstallResult{}, err
			}
			abs := filepath.Join(root, filepath.FromSlash(oldRel))
			info, statErr := os.Lstat(abs)
			if statErr != nil {
				if errors.Is(statErr, os.ErrNotExist) {
					continue
				}
				return InstallResult{}, statErr
			}
			if !info.Mode().IsRegular() {
				preserved = append(preserved, oldRel)
				unresolvedConflicts = append(unresolvedConflicts, InstallConflict{Path: oldRel, Kind: "preserved_modified_obsolete", Detail: "existing path is not a regular file; preserved"})
				continue
			}
			data, readErr := os.ReadFile(abs)
			if readErr != nil {
				return InstallResult{}, readErr
			}
			onDisk := sha256Hex(data)
			if onDisk != prevManifest.Files[oldRel] {
				preserved = append(preserved, oldRel)
				unresolvedConflicts = append(unresolvedConflicts, InstallConflict{Path: oldRel, Kind: "preserved_modified_obsolete", Detail: "managed file was modified by the user; preserved"})
				continue
			}
			removals = append(removals, oldRel)
		}
	}
	sort.Strings(removals)
	sort.Strings(preserved)
	sort.Slice(unresolvedConflicts, func(i, j int) bool { return unresolvedConflicts[i].Path < unresolvedConflicts[j].Path })

	rootDir, err := os.OpenRoot(root)
	if err != nil {
		return InstallResult{}, err
	}
	defer func() { _ = rootDir.Close() }()

	// Stage all new files in a private directory under root.
	stageDir, err := os.MkdirTemp(root, ".mawam-skills-stage-")
	if err != nil {
		return InstallResult{}, err
	}
	stageRel := filepath.Base(stageDir)
	stageCleanup := true
	defer func() {
		if stageCleanup {
			_ = rootDir.RemoveAll(stageRel)
		}
	}()
	for _, rel := range newPaths {
		stagePath := path.Join(stageRel, rel)
		if err := rootDir.MkdirAll(path.Dir(stagePath), 0o750); err != nil {
			return InstallResult{}, err
		}
		if err := rootDir.WriteFile(stagePath, extracted[rel], 0o644); err != nil {
			return InstallResult{}, err
		}
	}

	type backupEntry struct {
		rel      string
		existed  bool
		backupTo string
	}
	if err := rootDir.MkdirAll(path.Join(stageRel, ".backup"), 0o700); err != nil {
		return InstallResult{}, err
	}
	var backups []backupEntry
	moveToBackup := func(rel string) (backupEntry, error) {
		entry := backupEntry{rel: rel}
		dst := path.Join(stageRel, ".backup", rel)
		if _, statErr := rootDir.Lstat(rel); statErr == nil {
			if err := rootDir.MkdirAll(path.Dir(dst), 0o700); err != nil {
				return entry, err
			}
			if err := rootDir.Rename(rel, dst); err != nil {
				return entry, err
			}
			entry.existed = true
			entry.backupTo = dst
		} else if !errors.Is(statErr, os.ErrNotExist) {
			return entry, statErr
		}
		backups = append(backups, entry)
		return entry, nil
	}

	rollback := func() {
		for i := len(backups) - 1; i >= 0; i-- {
			b := backups[i]
			_ = rootDir.Remove(b.rel)
			if b.existed && b.backupTo != "" {
				_ = rootDir.MkdirAll(path.Dir(b.rel), 0o750)
				_ = rootDir.Rename(b.backupTo, b.rel)
			}
		}
	}

	newManifest := InstallManifest{
		BundleDigest: actualDigest,
		Files:        make(map[string]string, len(extracted)),
	}
	installed := make([]string, 0, len(extracted))
	hook := installerTestHook
	for _, rel := range newPaths {
		if hook != nil {
			if err := hook("before-write:" + rel); err != nil {
				rollback()
				return InstallResult{BundleDigest: actualDigest, RolledBack: true}, err
			}
		}
		if err := rootDir.MkdirAll(path.Dir(rel), 0o750); err != nil {
			rollback()
			return InstallResult{BundleDigest: actualDigest, RolledBack: true}, err
		}
		if _, err := moveToBackup(rel); err != nil {
			rollback()
			return InstallResult{BundleDigest: actualDigest, RolledBack: true}, err
		}
		if err := rootDir.Rename(path.Join(stageRel, rel), rel); err != nil {
			rollback()
			return InstallResult{BundleDigest: actualDigest, RolledBack: true}, err
		}
		newManifest.Files[rel] = sha256Hex(extracted[rel])
		installed = append(installed, rel)
	}
	sort.Strings(installed)

	for _, rel := range removals {
		if hook != nil {
			if err := hook("before-remove:" + rel); err != nil {
				rollback()
				return InstallResult{BundleDigest: actualDigest, RolledBack: true}, err
			}
		}
		if _, err := moveToBackup(rel); err != nil {
			rollback()
			return InstallResult{BundleDigest: actualDigest, RolledBack: true}, err
		}
	}

	if hook != nil {
		if err := hook("before-manifest"); err != nil {
			rollback()
			return InstallResult{BundleDigest: actualDigest, RolledBack: true}, err
		}
	}
	if _, err := moveToBackup(installManifestFile); err != nil {
		rollback()
		return InstallResult{BundleDigest: actualDigest, RolledBack: true}, err
	}
	manBytes, err := json.MarshalIndent(newManifest, "", "  ")
	if err != nil {
		rollback()
		return InstallResult{BundleDigest: actualDigest, RolledBack: true}, err
	}
	tmpManifestRel := path.Join(stageRel, "manifest.tmp")
	if err := rootDir.WriteFile(tmpManifestRel, manBytes, 0o644); err != nil {
		rollback()
		return InstallResult{BundleDigest: actualDigest, RolledBack: true}, err
	}
	if err := rootDir.Rename(tmpManifestRel, installManifestFile); err != nil {
		rollback()
		return InstallResult{BundleDigest: actualDigest, RolledBack: true}, err
	}

	// Success: drop backup and stage directory. Empty directories left behind are harmless.
	_ = rootDir.RemoveAll(stageRel)
	stageCleanup = false

	return InstallResult{
		BundleDigest: actualDigest,
		Installed:    installed,
		Removed:      removals,
		Preserved:    preserved,
		Conflicts:    unresolvedConflicts,
	}, nil
}

// RecoverInterruptedInstall removes stale staging directories left by a crashed install.
// It never touches user or managed files.
func RecoverInterruptedInstall(targetDir string) error {
	entries, err := os.ReadDir(targetDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), ".mawam-skills-stage-") {
			_ = os.RemoveAll(filepath.Join(targetDir, e.Name()))
		}
	}
	return nil
}

func loadValidatedManifest(root string) (InstallManifest, bool, error) {
	abs := filepath.Join(root, installManifestFile)
	info, err := os.Lstat(abs)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return InstallManifest{}, false, nil
		}
		return InstallManifest{}, false, err
	}
	if !info.Mode().IsRegular() {
		return InstallManifest{}, false, fmt.Errorf("%w: manifest path is not a regular file", ErrInvalidManifest)
	}
	raw, err := os.ReadFile(abs)
	if err != nil {
		return InstallManifest{}, false, err
	}
	if len(raw) > maxBundleTotalBytes {
		return InstallManifest{}, false, fmt.Errorf("%w: manifest exceeds size limit", ErrInvalidManifest)
	}
	var man InstallManifest
	if err := json.Unmarshal(raw, &man); err != nil {
		return InstallManifest{}, false, fmt.Errorf("%w: %v", ErrInvalidManifest, err)
	}
	if man.Files == nil {
		return InstallManifest{}, false, fmt.Errorf("%w: missing files map", ErrInvalidManifest)
	}
	seenFold := map[string]string{}
	for rel, digest := range man.Files {
		clean, err := cleanBundlePath(rel)
		if err != nil || clean != rel || clean == installManifestFile {
			return InstallManifest{}, false, fmt.Errorf("%w: unsafe manifest path %q", ErrInvalidManifest, rel)
		}
		if len(digest) != 64 {
			return InstallManifest{}, false, fmt.Errorf("%w: invalid digest for %q", ErrInvalidManifest, rel)
		}
		if _, decErr := hex.DecodeString(digest); decErr != nil {
			return InstallManifest{}, false, fmt.Errorf("%w: invalid digest for %q", ErrInvalidManifest, rel)
		}
		fold := strings.ToLower(rel)
		if other, dup := seenFold[fold]; dup && other != rel {
			return InstallManifest{}, false, fmt.Errorf("%w: case-fold path collision %q / %q", ErrInvalidManifest, other, rel)
		}
		seenFold[fold] = rel
	}
	return man, true, nil
}

// inspectExistingTarget returns whether rel exists, whether it is safely owned
// (managed by the previous manifest with an unchanged digest), and conflict detail.
func inspectExistingTarget(root, rel string, prev InstallManifest, prevExists bool) (exists, owned bool, kind, detail string, err error) {
	abs := filepath.Join(root, filepath.FromSlash(rel))
	info, statErr := os.Lstat(abs)
	if errors.Is(statErr, os.ErrNotExist) {
		// Check case-insensitive collision with a differently-cased existing entry.
		dir := filepath.Dir(abs)
		base := filepath.Base(abs)
		if entries, rErr := os.ReadDir(dir); rErr == nil {
			for _, e := range entries {
				if e.Name() != base && strings.EqualFold(e.Name(), base) {
					return true, false, "user_owned_collision", "case-fold collision with existing " + e.Name(), nil
				}
			}
		}
		return false, false, "", "", nil
	}
	if statErr != nil {
		return false, false, "", "", statErr
	}
	if !info.Mode().IsRegular() {
		return true, false, "unsafe_existing_path", "existing path is not a regular file", nil
	}
	if !prevExists {
		return true, false, "user_owned_collision", "existing file is not managed by a previous install", nil
	}
	recorded, inManifest := prev.Files[rel]
	if !inManifest {
		return true, false, "user_owned_collision", "existing file is not managed by a previous install", nil
	}
	data, readErr := os.ReadFile(abs)
	if readErr != nil {
		return false, false, "", "", readErr
	}
	if sha256Hex(data) != recorded {
		return true, false, "modified_managed_file", "managed file was modified by the user", nil
	}
	return true, true, "", "", nil
}

func validateTargetParents(root, rel string) error {
	if _, err := cleanBundlePath(rel); err != nil {
		return err
	}
	parts := strings.Split(rel, "/")
	cur := root
	for i := 0; i < len(parts)-1; i++ {
		cur = filepath.Join(cur, parts[i])
		info, err := os.Lstat(cur)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: symlink path component %q", ErrInstallConflict, rel)
		}
		if !info.IsDir() {
			return fmt.Errorf("%w: non-directory path component in %q", ErrInstallConflict, rel)
		}
	}
	return nil
}

func checkNoSymlinkComponent(root, rel string) error {
	cur := root
	for _, part := range strings.Split(rel, "/") {
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: symlink path component %q", ErrInstallConflict, rel)
		}
	}
	return nil
}

var errBundleDecompressedTooLarge = errors.New("skills bundle exceeds maximum decompressed size")

type cappedBundleReader struct {
	r    io.Reader
	left int64
}

func (c *cappedBundleReader) Read(p []byte) (int, error) {
	if c.left <= 0 {
		return 0, errBundleDecompressedTooLarge
	}
	if int64(len(p)) > c.left {
		p = p[:c.left]
	}
	n, err := c.r.Read(p)
	c.left -= int64(n)
	if err == nil && c.left <= 0 {
		return n, errBundleDecompressedTooLarge
	}
	return n, err
}

func extractSafeTarGz(bundleBytes []byte) (map[string][]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(bundleBytes))
	if err != nil {
		return nil, fmt.Errorf("invalid gzip bundle: %w", err)
	}
	defer func() { _ = gz.Close() }()

	// Bound decompressed bytes (tar headers + payloads) so a gzip bomb cannot consume
	// unbounded CPU/memory before the per-entry size checks run.
	capped := &cappedBundleReader{r: gz, left: maxBundleTotalBytes + 8*1024*1024}
	tr := tar.NewReader(capped)
	files := map[string][]byte{}
	foldSeen := map[string]string{}
	var totalBytes int64
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			if errors.Is(err, errBundleDecompressedTooLarge) {
				return nil, errBundleDecompressedTooLarge
			}
			return nil, fmt.Errorf("corrupt tar bundle: %w", err)
		}
		if hdr.Typeflag == tar.TypeDir {
			continue
		}
		if hdr.Typeflag != tar.TypeReg && hdr.Typeflag != tar.TypeRegA {
			return nil, fmt.Errorf("unsafe tar entry type %v for %q", hdr.Typeflag, hdr.Name)
		}
		clean, err := cleanBundlePath(hdr.Name)
		if err != nil {
			return nil, fmt.Errorf("unsafe tar path %q: %v", hdr.Name, err)
		}
		if clean == installManifestFile {
			return nil, fmt.Errorf("bundled path %q is reserved", clean)
		}
		if _, dup := files[clean]; dup {
			return nil, fmt.Errorf("duplicate tar entry %q", clean)
		}
		fold := strings.ToLower(clean)
		if other, collision := foldSeen[fold]; collision {
			return nil, fmt.Errorf("case-fold tar entry collision %q / %q", other, clean)
		}
		foldSeen[fold] = clean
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

func cleanBundlePath(raw string) (string, error) {
	if raw == "" || strings.ContainsAny(raw, "\\\x00") {
		return "", errors.New("empty or invalid characters")
	}
	if strings.HasPrefix(raw, "/") {
		return "", errors.New("absolute path")
	}
	trimmed := strings.TrimPrefix(raw, "./")
	for _, seg := range strings.Split(trimmed, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", errors.New("empty, dot, or traversal segment")
		}
		if strings.Contains(seg, ":") || strings.HasSuffix(seg, ".") || strings.HasSuffix(seg, " ") {
			return "", errors.New("windows-unsafe segment")
		}
	}
	clean := path.Clean(trimmed)
	if clean == "." || clean == "" || !fs.ValidPath(clean) {
		return "", errors.New("invalid relative path")
	}
	return clean, nil
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
