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
	wsCacheMu   sync.Mutex
	wsCache     map[string]WorkspaceSnapshot
}

var commitFailHook func(stage string) error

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

// WithProjectWriteLock runs fn under the project's authoritative source revision write lock,
// acquiring both an in-process mutex and the authoritative cross-process flock (.lock) before reading the committed marker.
func (s *Service) WithProjectWriteLock(ctx context.Context, projectID string, fn func(currentRev int64, currentDigest string) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	srcRoot, err := s.sourceRoot(projectID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(srcRoot, 0o750); err != nil {
		return err
	}
	unlock := s.lockWrite(projectID)
	defer unlock()
	return withFileLock(srcRoot, true, func() error {
		marker, exists, rErr := resolveCommittedMarker(srcRoot)
		if rErr != nil {
			return rErr
		}
		if !exists || marker.Revision <= 0 {
			return ErrNotFound
		}
		return fn(marker.Revision, marker.TreeDigest)
	})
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
		marker, exists, rErr := resolveCommittedMarker(srcRoot)
		if rErr != nil {
			return rErr
		}
		if exists {
			meta, mErr := readRevisionMeta(filepath.Join(srcRoot, revisionsDirName, revDirName(marker.Revision)))
			if mErr == nil {
				out = meta
				return nil
			}
			return ErrCorruptState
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
		marker, exists, rErr := resolveCommittedMarker(srcRoot)
		if rErr != nil {
			return rErr
		}
		if !exists {
			resp = TreeResponse{ProjectID: projectID, Revision: 0, Files: []FileEntry{}}
			return nil
		}
		revTree := filepath.Join(srcRoot, revisionsDirName, revDirName(marker.Revision), treeDirName)
		entries, totalBytes, scanErr := scanTreeEntries(revTree)
		if scanErr != nil {
			return scanErr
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
// ReadRawFile returns raw bounded file bytes and revision for relPath at revision (0 means current).
func (s *Service) ReadRawFile(ctx context.Context, projectID, relPath string, revision int64) ([]byte, FileContent, error) {
	if err := ctx.Err(); err != nil {
		return nil, FileContent{}, err
	}
	srcRoot, err := s.sourceRoot(projectID)
	if err != nil {
		return nil, FileContent{}, err
	}
	clean, err := CleanRelativePath(relPath)
	if err != nil {
		return nil, FileContent{}, err
	}
	unlock := s.lockRead(projectID)
	defer unlock()

	if _, statErr := os.Stat(srcRoot); errors.Is(statErr, os.ErrNotExist) {
		return nil, FileContent{}, ErrNotFound
	}

	var rawBytes []byte
	var out FileContent
	err = withFileLock(srcRoot, false, func() error {
		marker, exists, rErr := resolveCommittedMarker(srcRoot)
		if rErr != nil {
			return rErr
		}
		if !exists {
			return ErrNotFound
		}
		targetRev := marker.Revision
		if revision > 0 {
			if revision > marker.Revision {
				return ErrNotFound
			}
			if revision == marker.Revision {
				if _, ok := verifyPreparedOrCommitted(srcRoot, marker.Revision, marker.TreeDigest); !ok {
					return ErrNotFound
				}
			} else if _, ok := verifyProvablyCommitted(srcRoot, revision); !ok {
				return ErrNotFound
			}
			targetRev = revision
		}
		baseDir := filepath.Join(srcRoot, revisionsDirName, revDirName(targetRev), treeDirName)
		if _, rStat := os.Stat(baseDir); errors.Is(rStat, os.ErrNotExist) {
			return ErrNotFound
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
		rawBytes = raw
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
	return rawBytes, out, err
}

// ReadFile returns bounded file content for relPath at revision (0 means current).
func (s *Service) ReadFile(ctx context.Context, projectID, relPath string, revision int64) (FileContent, error) {
	_, fc, err := s.ReadRawFile(ctx, projectID, relPath, revision)
	return fc, err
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
			TreeDigest:   out.TreeDigest,
			Source:       src,
			ChangedPaths: out.ChangedPaths,
		})
	}
	return out, err
}

func (s *Service) commitChangesetLocked(srcRoot, projectID string, req ChangesetRequest, allowZeroInit bool) (RevisionMeta, error) {
	return s.commitChangesetWithExtraLocked(srcRoot, projectID, req, allowZeroInit, nil)
}

func (s *Service) commitChangesetWithExtraLocked(
	srcRoot, projectID string,
	req ChangesetRequest,
	allowZeroInit bool,
	prepareExtra func(nextRev int64, treeDigest string, committedAt time.Time, changedPaths []string) (map[string][]byte, error),
) (RevisionMeta, error) {
	var currentRev int64
	var currentDigest string
	marker, exists, rErr := resolveCommittedMarker(srcRoot)
	if rErr != nil {
		return RevisionMeta{}, rErr
	}
	if exists {
		currentRev = marker.Revision
		currentDigest = marker.TreeDigest
		// Durably finalize the marker-proven committed receipt before advancing to another revision.
		curCommittedPath := filepath.Join(srcRoot, revisionsDirName, revDirName(currentRev), committedFileName)
		if _, statErr := os.Stat(curCommittedPath); errors.Is(statErr, os.ErrNotExist) {
			receipt := committedManifest{
				ProjectID:   projectID,
				Revision:    marker.Revision,
				TreeDigest:  marker.TreeDigest,
				CommittedAt: marker.CommittedAt,
			}
			if receiptBytes, mErr := json.MarshalIndent(receipt, "", "  "); mErr == nil {
				if wErr := writeAtomic(curCommittedPath, append(receiptBytes, '\n'), 0o600); wErr != nil {
					return RevisionMeta{}, wErr
				}
			}
		}
		if err := reconcileRevSidecarsLocked(srcRoot, projectID, marker.Revision, marker.TreeDigest); err != nil {
			return RevisionMeta{}, err
		}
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

	// Stage exclusively from the current committed immutable revision snapshot.
	if currentRev > 0 {
		curRevTree := filepath.Join(revsDir, revDirName(currentRev), treeDirName)
		if err := copyTree(curRevTree, tmpTreeDir); err != nil {
			_ = os.RemoveAll(tmpRevDir)
			return RevisionMeta{}, err
		}
	} else {
		if err := os.MkdirAll(tmpTreeDir, 0o750); err != nil {
			_ = os.RemoveAll(tmpRevDir)
			return RevisionMeta{}, err
		}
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
	committed := committedManifest{
		ProjectID:   projectID,
		Revision:    nextRev,
		TreeDigest:  treeDigest,
		CommittedAt: now,
	}
	committedBytes, err := json.MarshalIndent(committed, "", "  ")
	if err != nil {
		_ = os.RemoveAll(tmpRevDir)
		return RevisionMeta{}, err
	}
	preparedBytes := append(committedBytes, '\n')
	if prepareExtra != nil {
		extraFiles, err := prepareExtra(nextRev, treeDigest, now, changedPaths)
		if err != nil {
			_ = os.RemoveAll(tmpRevDir)
			return RevisionMeta{}, err
		}
		for name, data := range extraFiles {
			if err := writeAtomic(filepath.Join(tmpRevDir, filepath.Base(name)), data, 0o600); err != nil {
				_ = os.RemoveAll(tmpRevDir)
				return RevisionMeta{}, err
			}
		}
	}
	if err := writeAtomic(filepath.Join(tmpRevDir, preparedFileName), preparedBytes, 0o600); err != nil {
		_ = os.RemoveAll(tmpRevDir)
		return RevisionMeta{}, err
	}

	if commitFailHook != nil {
		if err := commitFailHook("before_rename"); err != nil {
			_ = os.RemoveAll(tmpRevDir)
			return RevisionMeta{}, err
		}
	}

	_ = os.RemoveAll(finalRevDir)
	if err := os.Rename(tmpRevDir, finalRevDir); err != nil {
		_ = os.RemoveAll(tmpRevDir)
		return RevisionMeta{}, err
	}
	if err := syncDir(revsDir); err != nil {
		return RevisionMeta{}, err
	}

	if commitFailHook != nil {
		if err := commitFailHook("after_rename_before_marker"); err != nil {
			return RevisionMeta{}, err
		}
	}

	marker = revisionMarker{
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

	if commitFailHook != nil {
		if err := commitFailHook("after_marker_before_commit_receipt"); err != nil {
			return RevisionMeta{}, err
		}
	}

	// Write committed.json AFTER .revision.json has advanced so damaged-marker recovery never promotes a prepared revision.
	if err := writeAtomic(filepath.Join(finalRevDir, committedFileName), preparedBytes, 0o600); err != nil {
		return RevisionMeta{}, err
	}

	// Best-effort sync of top-level compatibility tree/ after .revision.json is committed.
	if commitFailHook == nil || commitFailHook("after_marker_before_mirror") == nil {
		stageWork := filepath.Join(srcRoot, ".tmp-tree")
		_ = os.RemoveAll(stageWork)
		if copyErr := copyTree(filepath.Join(finalRevDir, treeDirName), stageWork); copyErr == nil {
			workTree := filepath.Join(srcRoot, treeDirName)
			_ = os.RemoveAll(workTree)
			if renErr := os.Rename(stageWork, workTree); renErr != nil {
				_ = os.RemoveAll(stageWork)
			}
		} else {
			_ = os.RemoveAll(stageWork)
		}
	}

	pruneOldRevisionsWithReconcile(srcRoot, projectID, revsDir, MaxRetainedRevisions)
	return meta, nil
}
