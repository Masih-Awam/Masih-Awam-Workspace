package sourcefiles

import (
	"context"
	"errors"
	"os"
	"path/filepath"
)

// SourceHead is a lightweight view of the authoritative committed source revision.
type SourceHead struct {
	ProjectID  string `json:"projectId"`
	Revision   int64  `json:"revision"`
	TreeDigest string `json:"treeDigest"`
	Exists     bool   `json:"exists"`
}

// Head returns the authoritative committed source head using the committed revision marker
// and its committed/prepared receipt, taking only the shared project read lock. The common
// path reads a small fixed number of files and never walks the source tree.
func (s *Service) Head(ctx context.Context, projectID string) (SourceHead, error) {
	if err := ctx.Err(); err != nil {
		return SourceHead{}, err
	}
	srcRoot, err := s.sourceRoot(projectID)
	if err != nil {
		return SourceHead{}, err
	}
	unlock := s.lockRead(projectID)
	defer unlock()

	if _, statErr := os.Stat(srcRoot); errors.Is(statErr, os.ErrNotExist) {
		return SourceHead{ProjectID: projectID}, nil
	} else if statErr != nil {
		return SourceHead{}, statErr
	}
	if err := ctx.Err(); err != nil {
		return SourceHead{}, err
	}

	var out SourceHead
	err = withFileLock(srcRoot, false, func() error {
		marker, exists, rErr := cheapCommittedMarker(srcRoot)
		if rErr != nil {
			return rErr
		}
		if !exists {
			out = SourceHead{ProjectID: projectID}
			return nil
		}
		out = SourceHead{
			ProjectID:  projectID,
			Revision:   marker.Revision,
			TreeDigest: marker.TreeDigest,
			Exists:     true,
		}
		return nil
	})
	return out, err
}

// cheapCommittedMarker validates .revision.json against the committed/prepared receipt without
// scanning the tree. Damaged/missing markers fall back to the authoritative recovery path.
func cheapCommittedMarker(srcRoot string) (revisionMarker, bool, error) {
	if marker, err := readRevisionMarker(srcRoot); err == nil && marker.TreeDigest != "" {
		revDir := filepath.Join(srcRoot, revisionsDirName, revDirName(marker.Revision))
		if cm, mErr := readRevisionManifest(revDir, committedFileName); mErr == nil &&
			cm.Revision == marker.Revision && cm.TreeDigest == marker.TreeDigest {
			return marker, true, nil
		}
		if cm, mErr := readRevisionManifest(revDir, preparedFileName); mErr == nil &&
			cm.Revision == marker.Revision && cm.TreeDigest == marker.TreeDigest {
			return marker, true, nil
		}
	}
	return resolveCommittedMarker(srcRoot)
}
