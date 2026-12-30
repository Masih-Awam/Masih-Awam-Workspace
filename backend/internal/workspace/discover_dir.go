package workspace

import (
	"errors"
	"os"
	"path/filepath"
)

// DiscoverFromDir walks a checked-out repository directory with bounded traversal,
// ignoring caches/vendor/generated trees and rejecting symlink escapes.
func DiscoverFromDir(root string, revision int64, treeDigest string) (Project, error) {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return Project{}, err
	}
	realRoot, err := filepath.EvalSymlinks(rootAbs)
	if err != nil {
		return Project{}, err
	}
	var paths []string
	const maxVisited = 50000
	visited := 0
	err = filepath.WalkDir(realRoot, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		visited++
		if visited > maxVisited {
			return errors.New("repository traversal bound exceeded")
		}
		rel, rErr := filepath.Rel(realRoot, p)
		if rErr != nil {
			return rErr
		}
		if rel == "." {
			return nil
		}
		slash := filepath.ToSlash(rel)
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() {
			if excludedDirSegments[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() {
			paths = append(paths, slash)
		}
		return nil
	})
	if err != nil {
		return Project{}, err
	}
	return Discover(FileSource{
		Paths: paths,
		Read: func(rel string) ([]byte, bool) {
			clean, err := NormalizeRelPath(rel)
			if err != nil {
				return nil, false
			}
			b, err := os.ReadFile(filepath.Join(realRoot, filepath.FromSlash(clean)))
			if err != nil {
				return nil, false
			}
			return b, true
		},
	}, revision, treeDigest)
}
