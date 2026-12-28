package sourcefiles

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func readRevisionMeta(revDir string) (RevisionMeta, error) {
	var meta RevisionMeta
	raw, err := os.ReadFile(filepath.Join(revDir, metaFileName))
	if err != nil {
		return meta, err
	}
	if err := json.Unmarshal(raw, &meta); err != nil {
		return meta, err
	}
	return meta, nil
}

// History returns committed revision metadata ordered newest first.
func (s *Service) History(ctx context.Context, projectID string, limit int) ([]RevisionMeta, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > MaxRetainedRevisions {
		limit = MaxRetainedRevisions
	}
	srcRoot, err := s.sourceRoot(projectID)
	if err != nil {
		return nil, err
	}
	unlock := s.lockRead(projectID)
	defer unlock()

	revsDir := filepath.Join(srcRoot, revisionsDirName)
	if _, statErr := os.Stat(revsDir); errors.Is(statErr, os.ErrNotExist) {
		return []RevisionMeta{}, nil
	}

	var out []RevisionMeta
	err = withFileLock(srcRoot, false, func() error {
		marker, exists, rErr := resolveCommittedMarker(srcRoot)
		if rErr != nil {
			return rErr
		}
		if !exists {
			return nil
		}
		entries, err := os.ReadDir(revsDir)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			revNum, ok := parseRevDirName(entry.Name())
			if !ok || revNum > marker.Revision {
				continue
			}
			revDir := filepath.Join(revsDir, entry.Name())
			if revNum == marker.Revision {
				if _, ok := verifyPreparedOrCommitted(srcRoot, revNum, marker.TreeDigest); !ok {
					continue
				}
			} else if _, ok := verifyProvablyCommitted(srcRoot, revNum); !ok {
				continue
			}
			if meta, mErr := readRevisionMeta(revDir); mErr == nil {
				out = append(out, meta)
			}
		}
		sort.Slice(out, func(i, j int) bool {
			return out[i].Revision > out[j].Revision
		})
		if len(out) > limit {
			out = out[:limit]
		}
		return nil
	})
	return out, err
}

// Diff compares two revisions (defaulting to previous vs current when 0) and returns per-file unified diffs.
func (s *Service) Diff(ctx context.Context, projectID string, fromRev, toRev int64, filterPath string) (DiffResponse, error) {
	if err := ctx.Err(); err != nil {
		return DiffResponse{}, err
	}
	srcRoot, err := s.sourceRoot(projectID)
	if err != nil {
		return DiffResponse{}, err
	}
	var cleanFilter string
	if strings.TrimSpace(filterPath) != "" {
		cleanFilter, err = CleanRelativePath(filterPath)
		if err != nil {
			return DiffResponse{}, err
		}
	}
	unlock := s.lockRead(projectID)
	defer unlock()

	var resp DiffResponse
	err = withFileLock(srcRoot, false, func() error {
		marker, exists, rErr := resolveCommittedMarker(srcRoot)
		if rErr != nil {
			return rErr
		}
		if !exists {
			return ErrNotFound
		}
		if toRev <= 0 {
			toRev = marker.Revision
		}
		if toRev > marker.Revision {
			return ErrNotFound
		}
		if toRev == marker.Revision {
			if _, ok := verifyPreparedOrCommitted(srcRoot, toRev, marker.TreeDigest); !ok {
				return ErrNotFound
			}
		} else if _, ok := verifyProvablyCommitted(srcRoot, toRev); !ok {
			return ErrNotFound
		}
		if fromRev <= 0 {
			if toRev > 1 {
				fromRev = toRev - 1
			} else {
				fromRev = 0
			}
		}
		if fromRev > 0 {
			if fromRev > marker.Revision {
				return ErrNotFound
			}
			if fromRev == marker.Revision {
				if _, ok := verifyPreparedOrCommitted(srcRoot, fromRev, marker.TreeDigest); !ok {
					return ErrNotFound
				}
			} else if _, ok := verifyProvablyCommitted(srcRoot, fromRev); !ok {
				return ErrNotFound
			}
		}

		fromMap := map[string]FileEntry{}
		if fromRev > 0 {
			fromTree := filepath.Join(srcRoot, revisionsDirName, revDirName(fromRev), treeDirName)
			if _, sErr := os.Stat(fromTree); errors.Is(sErr, os.ErrNotExist) {
				return ErrNotFound
			}
			entries, _, sErr := scanTreeEntries(fromTree)
			if sErr != nil {
				return sErr
			}
			for _, e := range entries {
				fromMap[e.Path] = e
			}
		}

		toTree := filepath.Join(srcRoot, revisionsDirName, revDirName(toRev), treeDirName)
		if _, sErr := os.Stat(toTree); errors.Is(sErr, os.ErrNotExist) {
			return ErrNotFound
		}
		toEntries, _, sErr := scanTreeEntries(toTree)
		if sErr != nil {
			return sErr
		}
		toMap := make(map[string]FileEntry, len(toEntries))
		for _, e := range toEntries {
			toMap[e.Path] = e
		}

		allPathsSet := make(map[string]bool)
		for p := range fromMap {
			allPathsSet[p] = true
		}
		for p := range toMap {
			allPathsSet[p] = true
		}
		allPaths := make([]string, 0, len(allPathsSet))
		for p := range allPathsSet {
			if cleanFilter != "" && p != cleanFilter {
				continue
			}
			allPaths = append(allPaths, p)
		}
		sort.Strings(allPaths)

		var diffs []FileDiff
		for _, p := range allPaths {
			before, hasBefore := fromMap[p]
			after, hasAfter := toMap[p]
			if hasBefore && hasAfter && before.SHA256 == after.SHA256 {
				continue
			}
			status := "modified"
			if !hasBefore {
				status = "added"
			} else if !hasAfter {
				status = "deleted"
			}
			binary := (hasBefore && before.Binary) || (hasAfter && after.Binary)
			var unified string
			if !binary {
				var beforeText, afterText string
				if hasBefore {
					if raw, rErr := os.ReadFile(filepath.Join(srcRoot, revisionsDirName, revDirName(fromRev), treeDirName, filepath.FromSlash(p))); rErr == nil {
						beforeText = string(raw)
					}
				}
				if hasAfter {
					if raw, rErr := os.ReadFile(filepath.Join(toTree, filepath.FromSlash(p))); rErr == nil {
						afterText = string(raw)
					}
				}
				unified = ComputeUnifiedDiff(p, beforeText, afterText)
			}
			diffs = append(diffs, FileDiff{
				Path:       p,
				Status:     status,
				Binary:     binary,
				Unified:    unified,
				BeforeHash: before.SHA256,
				AfterHash:  after.SHA256,
			})
		}

		resp = DiffResponse{
			ProjectID:    projectID,
			FromRevision: fromRev,
			ToRevision:   toRev,
			Files:        diffs,
		}
		return nil
	})
	return resp, err
}

// Revert restores the exact file tree of targetRev as a new OCC-checked revision.
func (s *Service) Revert(ctx context.Context, projectID string, targetRev, expectedRev int64, author, source, message string) (RevisionMeta, error) {
	if err := ctx.Err(); err != nil {
		return RevisionMeta{}, err
	}
	if targetRev <= 0 {
		return RevisionMeta{}, ErrNotFound
	}
	srcRoot, err := s.sourceRoot(projectID)
	if err != nil {
		return RevisionMeta{}, err
	}
	unlock := s.lockWrite(projectID)
	defer unlock()

	if _, statErr := os.Stat(srcRoot); errors.Is(statErr, os.ErrNotExist) {
		return RevisionMeta{}, ErrNotFound
	}

	var out RevisionMeta
	err = withFileLock(srcRoot, true, func() error {
		marker, exists, rErr := resolveCommittedMarker(srcRoot)
		if rErr != nil {
			return rErr
		}
		if !exists {
			return ErrNotFound
		}
		if expectedRev != marker.Revision {
			return &RevisionConflictError{
				ProjectID:         projectID,
				Expected:          expectedRev,
				Current:           marker.Revision,
				CurrentTreeDigest: marker.TreeDigest,
			}
		}
		if targetRev > marker.Revision {
			return ErrNotFound
		}
		if targetRev == marker.Revision {
			if _, ok := verifyPreparedOrCommitted(srcRoot, targetRev, marker.TreeDigest); !ok {
				return ErrNotFound
			}
		} else if _, ok := verifyProvablyCommitted(srcRoot, targetRev); !ok {
			return ErrNotFound
		}

		targetTreeDir := filepath.Join(srcRoot, revisionsDirName, revDirName(targetRev), treeDirName)
		if _, sErr := os.Stat(targetTreeDir); errors.Is(sErr, os.ErrNotExist) {
			return ErrNotFound
		}
		targetEntries, _, err := scanTreeEntries(targetTreeDir)
		if err != nil {
			return err
		}
		curEntries, _, err := scanTreeEntries(filepath.Join(srcRoot, revisionsDirName, revDirName(marker.Revision), treeDirName))
		if err != nil {
			return err
		}

		targetSet := make(map[string]bool, len(targetEntries))
		var ops []ChangeOp
		for _, e := range targetEntries {
			targetSet[e.Path] = true
			raw, rErr := os.ReadFile(filepath.Join(targetTreeDir, filepath.FromSlash(e.Path)))
			if rErr != nil {
				return rErr
			}
			ops = append(ops, ChangeOp{Op: "upsert", Path: e.Path, Content: string(raw)})
		}
		for _, e := range curEntries {
			if !targetSet[e.Path] {
				ops = append(ops, ChangeOp{Op: "delete", Path: e.Path})
			}
		}
		if len(ops) == 0 {
			return ErrEmptyChangeset
		}

		msg := strings.TrimSpace(message)
		if msg == "" {
			msg = fmt.Sprintf("Revert to revision %d", targetRev)
		}
		meta, cErr := s.commitChangesetLocked(srcRoot, projectID, ChangesetRequest{
			ExpectedRevision: expectedRev,
			Message:          msg,
			Author:           author,
			Source:           source,
			Ops:              ops,
		}, false)
		if cErr != nil {
			return cErr
		}
		out = meta
		return nil
	})
	if err == nil && s.events != nil {
		src := source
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
