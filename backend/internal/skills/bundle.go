package skills

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"sort"
	"time"
)

// BuildDeterministicBundle packages skillsFS into a reproducible tar.gz archive
// (sorted paths, zero timestamps, uid/gid 0, fixed 0644 permissions) and returns
// its bytes and SHA-256 hex digest.
func BuildDeterministicBundle(skillsFS fs.FS) ([]byte, string, error) {
	var paths []string
	if err := fs.WalkDir(skillsFS, ".", func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() || p == "." {
			return walkErr
		}
		paths = append(paths, p)
		return nil
	}); err != nil {
		return nil, "", fmt.Errorf("walk skills fs: %w", err)
	}
	sort.Strings(paths)

	var buf bytes.Buffer
	gz, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return nil, "", err
	}
	gz.ModTime = time.Unix(0, 0).UTC()
	gz.Name = "masih-awam-skills.tar"

	tw := tar.NewWriter(gz)
	zeroTime := time.Unix(0, 0).UTC()
	for _, p := range paths {
		data, rErr := fs.ReadFile(skillsFS, p)
		if rErr != nil {
			return nil, "", fmt.Errorf("read %s: %w", p, rErr)
		}
		hdr := &tar.Header{
			Name:     p,
			Mode:     0o644,
			Size:     int64(len(data)),
			ModTime:  zeroTime,
			Typeflag: tar.TypeReg,
			Format:   tar.FormatUSTAR,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return nil, "", err
		}
		if _, err := tw.Write(data); err != nil {
			return nil, "", err
		}
	}
	if err := tw.Close(); err != nil {
		return nil, "", err
	}
	if err := gz.Close(); err != nil {
		return nil, "", err
	}
	raw := buf.Bytes()
	sum := sha256.Sum256(raw)
	return raw, hex.EncodeToString(sum[:]), nil
}
