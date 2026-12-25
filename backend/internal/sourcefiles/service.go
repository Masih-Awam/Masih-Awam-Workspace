package sourcefiles

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

// Service manages canonical High-Code project source trees, atomic revisions, OCC, and SSE events.
type Service struct {
	projectsDir string
	events      *studio.EventBus
	mu          sync.Mutex
	locks       map[string]*sync.RWMutex
}

// NewService creates a project-scoped canonical source service rooted at projectsDir.
func NewService(projectsDir string, events *studio.EventBus) *Service {
	return &Service{
		projectsDir: strings.TrimSpace(projectsDir),
		events:      events,
		locks:       make(map[string]*sync.RWMutex),
	}
}

func (s *Service) projectMutex(projectID string) *sync.RWMutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.locks == nil {
		s.locks = make(map[string]*sync.RWMutex)
	}
	mu := s.locks[projectID]
	if mu == nil {
		mu = &sync.RWMutex{}
		s.locks[projectID] = mu
	}
	return mu
}

func (s *Service) lockRead(projectID string) func() {
	mu := s.projectMutex(projectID)
	mu.RLock()
	return mu.RUnlock
}

func (s *Service) lockWrite(projectID string) func() {
	mu := s.projectMutex(projectID)
	mu.Lock()
	return mu.Unlock
}

func (s *Service) sourceRoot(projectID string) (string, error) {
	if s.projectsDir == "" || !domain.ValidProjectID(projectID) {
		return "", domain.ErrInvalidProject
	}
	return filepath.Join(s.projectsDir, projectID, sourceDirName), nil
}

// InitBlank idempotently initializes revision 1 for a new High-Code project with a minimal README.md.
func (s *Service) InitBlank(ctx context.Context, projectID, projectName, author string) (RevisionMeta, error) {
	if err := ctx.Err(); err != nil {
		return RevisionMeta{}, err
	}
	srcRoot, err := s.sourceRoot(projectID)
	if err != nil {
		return RevisionMeta{}, err
	}
	unlock := s.lockWrite(projectID)
	defer unlock()

	if err := os.MkdirAll(srcRoot, 0o750); err != nil {
		return RevisionMeta{}, err
	}
	var out RevisionMeta
	err = withFileLock(srcRoot, true, func() error {
		if marker, mErr := readRevisionMarker(srcRoot); mErr == nil {
			meta, rErr := readRevisionMeta(filepath.Join(srcRoot, revisionsDirName, revDirName(marker.Revision)))
			if rErr == nil {
				out = meta
				return nil
			}
		}
		name := strings.TrimSpace(projectName)
		if name == "" {
			name = projectID
		}
		readme := fmt.Sprintf("# %s\n\nHigh-Code Workspace project.\n", name)
		meta, commitErr := s.commitChangesetLocked(srcRoot, projectID, ChangesetRequest{
			ExpectedRevision: 0,
			Message:          "Initialize blank High-Code project",
			Author:           author,
			Source:           "http",
			Ops: []ChangeOp{
				{Op: "upsert", Path: "README.md", Content: readme},
			},
		}, true)
		if commitErr != nil {
			return commitErr
		}
		out = meta
		return nil
	})
	return out, err
}

// Tree returns the canonical file tree and current revision for a High-Code project.
func (s *Service) Tree(ctx context.Context, projectID string) (TreeResponse, error) {
	if err := ctx.Err(); err != nil {
		return TreeResponse{}, err
	}
	srcRoot, err := s.sourceRoot(projectID)
	if err != nil {
		return TreeResponse{}, err
	}
	unlock := s.lockRead(projectID)
	defer unlock()

	if _, statErr := os.Stat(srcRoot); errors.Is(statErr, os.ErrNotExist) {
		return TreeResponse{ProjectID: projectID, Revision: 0, Files: []FileEntry{}}, nil
	}

	var resp TreeResponse
	err = withFileLock(srcRoot, false, func() error {
		marker, mErr := readRevisionMarker(srcRoot)
		if mErr != nil {
			return nil
		}
		treeDir := filepath.Join(srcRoot, treeDirName)
		entries, totalBytes, scanErr := scanTreeEntries(treeDir)
		if scanErr != nil {
			// Fall back to committed revision snapshot if working tree was damaged
			revTree := filepath.Join(srcRoot, revisionsDirName, revDirName(marker.Revision), treeDirName)
			entries, totalBytes, scanErr = scanTreeEntries(revTree)
			if scanErr != nil {
				return scanErr
			}
		}
		resp = TreeResponse{
			ProjectID:  projectID,
			Revision:   marker.Revision,
			TreeDigest: marker.TreeDigest,
			FileCount:  len(entries),
			TotalBytes: totalBytes,
			Files:      entries,
		}
		return nil
	})
	return resp, err
}

// ReadFile reads a single bounded file from the current canonical tree (revision == 0) or a historical revision.
func (s *Service) ReadFile(ctx context.Context, projectID, relPath string, revision int64) (FileContent, error) {
	if err := ctx.Err(); err != nil {
		return FileContent{}, err
	}
	srcRoot, err := s.sourceRoot(projectID)
	if err != nil {
		return FileContent{}, err
	}
	clean, err := CleanRelativePath(relPath)
	if err != nil {
		return FileContent{}, err
	}
	unlock := s.lockRead(projectID)
	defer unlock()

	if _, statErr := os.Stat(srcRoot); errors.Is(statErr, os.ErrNotExist) {
		return FileContent{}, ErrNotFound
	}

	var out FileContent
	err = withFileLock(srcRoot, false, func() error {
		marker, mErr := readRevisionMarker(srcRoot)
		if mErr != nil {
			return ErrNotFound
		}
		targetRev := marker.Revision
		baseDir := filepath.Join(srcRoot, treeDirName)
		if revision > 0 {
			targetRev = revision
			baseDir = filepath.Join(srcRoot, revisionsDirName, revDirName(revision), treeDirName)
			if _, rStat := os.Stat(baseDir); errors.Is(rStat, os.ErrNotExist) {
				return ErrNotFound
			}
		}
		diskPath, jErr := SafeJoin(baseDir, clean)
		if jErr != nil {
			return jErr
		}
		info, lErr := os.Lstat(diskPath)
		if lErr != nil || info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return ErrNotFound
		}
		f, oErr := os.Open(diskPath)
		if oErr != nil {
			return ErrNotFound
		}
		defer func() { _ = f.Close() }()

		raw, rErr := io.ReadAll(io.LimitReader(f, MaxFileBytes+1))
		if rErr != nil {
			return rErr
		}
		truncated := int64(len(raw)) > MaxFileBytes
		if truncated {
			raw = raw[:MaxFileBytes]
		}
		binary := isBinaryBytes(raw)
		content := ""
		if !binary {
			content = string(raw)
		}
		out = FileContent{
			Path:      clean,
			Content:   content,
			Binary:    binary,
			Truncated: truncated,
			Size:      info.Size(),
			SHA256:    sha256Hex(raw),
			Revision:  targetRev,
		}
		return nil
	})
	return out, err
}

// Search performs a bounded case-insensitive text search across the canonical source tree.
func (s *Service) Search(ctx context.Context, projectID, query string, limit int) ([]SearchMatch, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	q := strings.TrimSpace(query)
	if q == "" {
		return []SearchMatch{}, nil
	}
	if limit <= 0 || limit > MaxSearchMatches {
		limit = MaxSearchMatches
	}
	treeResp, err := s.Tree(ctx, projectID)
	if err != nil {
		return nil, err
	}
	qLower := strings.ToLower(q)
	var matches []SearchMatch
	for _, entry := range treeResp.Files {
		if len(matches) >= limit {
			break
		}
		if entry.Binary || entry.Size > MaxFileBytes {
			continue
		}
		fc, fErr := s.ReadFile(ctx, projectID, entry.Path, 0)
		if fErr != nil || fc.Binary {
			continue
		}
		scanner := bufio.NewScanner(strings.NewReader(fc.Content))
		scanner.Buffer(make([]byte, 0, 64*1024), int(MaxFileBytes))
		lineNo := 0
		for scanner.Scan() {
			lineNo++
			line := scanner.Text()
			idx := strings.Index(strings.ToLower(line), qLower)
			if idx >= 0 {
				preview := strings.TrimSpace(line)
				if len(preview) > 200 {
					preview = preview[:200] + "..."
				}
				matches = append(matches, SearchMatch{
					Path:    entry.Path,
					Line:    lineNo,
					Column:  idx + 1,
					Preview: preview,
				})
				if len(matches) >= limit {
					break
				}
			}
		}
	}
	return matches, nil
}

// ApplyChangeset atomically applies file operations if ExpectedRevision matches the current revision.
func (s *Service) ApplyChangeset(ctx context.Context, projectID string, req ChangesetRequest) (RevisionMeta, error) {
	if err := ctx.Err(); err != nil {
		return RevisionMeta{}, err
	}
	if len(req.Ops) == 0 {
		return RevisionMeta{}, ErrEmptyChangeset
	}
	if len(req.Ops) > MaxOpsPerChangeset {
		return RevisionMeta{}, ErrStorageLimit
	}
	srcRoot, err := s.sourceRoot(projectID)
	if err != nil {
		return RevisionMeta{}, err
	}
	unlock := s.lockWrite(projectID)
	defer unlock()

	if err := os.MkdirAll(srcRoot, 0o750); err != nil {
		return RevisionMeta{}, err
	}
	var out RevisionMeta
	err = withFileLock(srcRoot, true, func() error {
		meta, cErr := s.commitChangesetLocked(srcRoot, projectID, req, false)
		if cErr != nil {
			return cErr
		}
		out = meta
		return nil
	})
	if err == nil && s.events != nil {
		src := req.Source
		if src == "" {
			src = "http"
		}
		s.events.Publish(studio.ProjectEvent{
			Type:         "source.updated",
			ProjectID:    projectID,
			Revision:     out.Revision,
			Source:       src,
			ChangedPaths: out.ChangedPaths,
		})
	}
	return out, err
}

func (s *Service) commitChangesetLocked(srcRoot, projectID string, req ChangesetRequest, allowZeroInit bool) (RevisionMeta, error) {
	var currentRev int64
	var currentDigest string
	if marker, err := readRevisionMarker(srcRoot); err == nil {
		currentRev = marker.Revision
		currentDigest = marker.TreeDigest
	}
	if !allowZeroInit && req.ExpectedRevision != currentRev {
		return RevisionMeta{}, &RevisionConflictError{
			ProjectID:         projectID,
			Expected:          req.ExpectedRevision,
			Current:           currentRev,
			CurrentTreeDigest: currentDigest,
		}
	}

	nextRev := currentRev + 1
	revsDir := filepath.Join(srcRoot, revisionsDirName)
	if err := os.MkdirAll(revsDir, 0o750); err != nil {
		return RevisionMeta{}, err
	}
	cleanupTempRevs(revsDir)

	tmpRevDir := filepath.Join(revsDir, ".tmp-"+revDirName(nextRev))
	finalRevDir := filepath.Join(revsDir, revDirName(nextRev))
	_ = os.RemoveAll(tmpRevDir)
	tmpTreeDir := filepath.Join(tmpRevDir, treeDirName)

	// Stage from current canonical tree (or current revision snapshot)
	curTreeDir := filepath.Join(srcRoot, treeDirName)
	if _, err := os.Stat(curTreeDir); errors.Is(err, os.ErrNotExist) && currentRev > 0 {
		curTreeDir = filepath.Join(revsDir, revDirName(currentRev), treeDirName)
	}
	if err := copyTree(curTreeDir, tmpTreeDir); err != nil {
		_ = os.RemoveAll(tmpRevDir)
		return RevisionMeta{}, err
	}

	changedSet := make(map[string]bool)
	for _, op := range req.Ops {
		switch op.Op {
		case "upsert":
			if int64(len(op.Content)) > MaxFileBytes {
				_ = os.RemoveAll(tmpRevDir)
				return RevisionMeta{}, ErrFileTooLarge
			}
			target, err := SafeJoin(tmpTreeDir, op.Path)
			if err != nil {
				_ = os.RemoveAll(tmpRevDir)
				return RevisionMeta{}, err
			}
			if err := writeAtomic(target, []byte(op.Content), 0o600); err != nil {
				_ = os.RemoveAll(tmpRevDir)
				return RevisionMeta{}, err
			}
			clean, _ := CleanRelativePath(op.Path)
			changedSet[clean] = true
		case "delete":
			target, err := SafeJoin(tmpTreeDir, op.Path)
			if err != nil {
				_ = os.RemoveAll(tmpRevDir)
				return RevisionMeta{}, err
			}
			if err := os.Remove(target); err != nil && !errors.Is(err, os.ErrNotExist) {
				_ = os.RemoveAll(tmpRevDir)
				return RevisionMeta{}, err
			}
			pruneEmptyDirs(tmpTreeDir, filepath.Dir(target))
			clean, _ := CleanRelativePath(op.Path)
			changedSet[clean] = true
		case "rename":
			oldTarget, err := SafeJoin(tmpTreeDir, op.OldPath)
			if err != nil {
				_ = os.RemoveAll(tmpRevDir)
				return RevisionMeta{}, err
			}
			newTarget, err := SafeJoin(tmpTreeDir, op.Path)
			if err != nil {
				_ = os.RemoveAll(tmpRevDir)
				return RevisionMeta{}, err
			}
			data, err := os.ReadFile(oldTarget)
			if err != nil {
				_ = os.RemoveAll(tmpRevDir)
				if errors.Is(err, os.ErrNotExist) {
					return RevisionMeta{}, ErrNotFound
				}
				return RevisionMeta{}, err
			}
			if err := writeAtomic(newTarget, data, 0o600); err != nil {
				_ = os.RemoveAll(tmpRevDir)
				return RevisionMeta{}, err
			}
			if oldTarget != newTarget {
				_ = os.Remove(oldTarget)
				pruneEmptyDirs(tmpTreeDir, filepath.Dir(oldTarget))
			}
			oldClean, _ := CleanRelativePath(op.OldPath)
			newClean, _ := CleanRelativePath(op.Path)
			changedSet[oldClean] = true
			changedSet[newClean] = true
		default:
			_ = os.RemoveAll(tmpRevDir)
			return RevisionMeta{}, ErrInvalidOp
		}
	}

	entries, totalBytes, err := scanTreeEntries(tmpTreeDir)
	if err != nil {
		_ = os.RemoveAll(tmpRevDir)
		return RevisionMeta{}, err
	}
	if len(entries) > MaxFilesPerProject || totalBytes > MaxProjectBytes {
		_ = os.RemoveAll(tmpRevDir)
		return RevisionMeta{}, ErrStorageLimit
	}

	changedPaths := make([]string, 0, len(changedSet))
	for p := range changedSet {
		changedPaths = append(changedPaths, p)
	}
	sort.Strings(changedPaths)

	now := time.Now().UTC()
	treeDigest := computeTreeDigest(entries)
	msg := strings.TrimSpace(req.Message)
	if msg == "" {
		msg = fmt.Sprintf("Revision %d", nextRev)
	}
	meta := RevisionMeta{
		Revision:     nextRev,
		TreeDigest:   treeDigest,
		Message:      msg,
		Author:       req.Author,
		Source:       req.Source,
		ChangedPaths: changedPaths,
		FileCount:    len(entries),
		TotalBytes:   totalBytes,
		CommittedAt:  now,
	}

	manifestBytes, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		_ = os.RemoveAll(tmpRevDir)
		return RevisionMeta{}, err
	}
	if err := writeAtomic(filepath.Join(tmpRevDir, manifestFileName), append(manifestBytes, '\n'), 0o600); err != nil {
		_ = os.RemoveAll(tmpRevDir)
		return RevisionMeta{}, err
	}
	metaBytes, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		_ = os.RemoveAll(tmpRevDir)
		return RevisionMeta{}, err
	}
	if err := writeAtomic(filepath.Join(tmpRevDir, metaFileName), append(metaBytes, '\n'), 0o600); err != nil {
		_ = os.RemoveAll(tmpRevDir)
		return RevisionMeta{}, err
	}

	_ = os.RemoveAll(finalRevDir)
	if err := os.Rename(tmpRevDir, finalRevDir); err != nil {
		_ = os.RemoveAll(tmpRevDir)
		return RevisionMeta{}, err
	}
	if err := syncDir(revsDir); err != nil {
		return RevisionMeta{}, err
	}

	// Sync canonical working tree/ from finalRevDir/tree/ before advancing .revision.json
	stageWork := filepath.Join(srcRoot, ".tmp-tree")
	_ = os.RemoveAll(stageWork)
	if err := copyTree(filepath.Join(finalRevDir, treeDirName), stageWork); err != nil {
		_ = os.RemoveAll(stageWork)
		return RevisionMeta{}, err
	}
	workTree := filepath.Join(srcRoot, treeDirName)
	_ = os.RemoveAll(workTree)
	if err := os.Rename(stageWork, workTree); err != nil {
		_ = os.RemoveAll(stageWork)
		return RevisionMeta{}, err
	}

	marker := revisionMarker{
		ProjectID:   projectID,
		Revision:    nextRev,
		TreeDigest:  treeDigest,
		CommittedAt: now,
	}
	markerBytes, err := json.MarshalIndent(marker, "", "  ")
	if err != nil {
		return RevisionMeta{}, err
	}
	if err := writeAtomic(filepath.Join(srcRoot, revisionFileName), append(markerBytes, '\n'), 0o600); err != nil {
		return RevisionMeta{}, err
	}

	pruneOldRevisions(revsDir, MaxRetainedRevisions)
	return meta, nil
}
