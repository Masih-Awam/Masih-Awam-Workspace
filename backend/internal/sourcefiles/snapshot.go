package sourcefiles

import (
	"context"
	"errors"
	"os"
	"path/filepath"
)

// TreeAtRevision returns the immutable file tree metadata for an explicit committed revision.
// revision <= 0 resolves to the current committed revision. Historical revisions are verified
// against their committed tree digest before being returned.
func (s *Service) TreeAtRevision(ctx context.Context, projectID string, revision int64) (TreeResponse, error) {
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
		if revision <= 0 {
			return TreeResponse{ProjectID: projectID, Revision: 0, Files: []FileEntry{}}, nil
		}
		return TreeResponse{}, ErrNotFound
	}

	var resp TreeResponse
	err = withFileLock(srcRoot, false, func() error {
		marker, exists, rErr := resolveCommittedMarker(srcRoot)
		if rErr != nil {
			return rErr
		}
		if !exists {
			if revision <= 0 {
				resp = TreeResponse{ProjectID: projectID, Revision: 0, Files: []FileEntry{}}
				return nil
			}
			return ErrNotFound
		}
		targetRev := marker.Revision
		treeDigest := marker.TreeDigest
		if revision > 0 {
			if revision > marker.Revision {
				return ErrNotFound
			}
			if revision == marker.Revision {
				if _, ok := verifyPreparedOrCommitted(srcRoot, revision, marker.TreeDigest); !ok {
					return ErrNotFound
				}
			} else {
				cm, ok := verifyProvablyCommitted(srcRoot, revision)
				if !ok {
					return ErrNotFound
				}
				treeDigest = cm.TreeDigest
			}
			targetRev = revision
		}
		revTree := filepath.Join(srcRoot, revisionsDirName, revDirName(targetRev), treeDirName)
		if _, statErr := os.Stat(revTree); errors.Is(statErr, os.ErrNotExist) {
			return ErrNotFound
		}
		entries, totalBytes, scanErr := scanTreeEntries(revTree)
		if scanErr != nil {
			return scanErr
		}
		resp = TreeResponse{
			ProjectID:  projectID,
			Revision:   targetRev,
			TreeDigest: treeDigest,
			FileCount:  len(entries),
			TotalBytes: totalBytes,
			Files:      entries,
		}
		return nil
	})
	return resp, err
}
