package sourcefiles

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	DefaultCheckoutMaxFiles = 100
	MaxCheckoutFiles        = 200
	DefaultCheckoutMaxBytes = 512 * 1024
	MaxCheckoutBytes        = 2 * 1024 * 1024
)

var excludedCheckoutPatterns = []string{
	".git/", ".mawam/", ".revisions/", ".checkpoints/", ".reports/",
	".revision.json", ".handoff.json", ".lock", ".env", ".env.*",
	"node_modules/", "target/", "dist/", "build/", ".cache/", "__pycache__/",
}

// CheckoutRequest configures a bounded, paginated immutable-revision checkout.
type CheckoutRequest struct {
	Revision int64  `json:"revision,omitempty"`
	Cursor   string `json:"cursor,omitempty"`
	MaxFiles int    `json:"maxFiles,omitempty"`
	MaxBytes int    `json:"maxBytes,omitempty"`
}

// CheckoutFile holds one file's metadata and bounded content in a bulk checkout page.
type CheckoutFile struct {
	Path     string `json:"path"`
	Content  string `json:"content,omitempty"`
	Encoding string `json:"encoding"` // "utf-8" | "base64" | "omitted"
	Size     int64  `json:"size"`
	SHA256   string `json:"sha256"`
	Binary   bool   `json:"binary,omitempty"`
}

// CheckoutResponse returns a paginated snapshot of an immutable source revision.
type CheckoutResponse struct {
	ProjectID        string         `json:"projectId"`
	Revision         int64          `json:"revision"`
	TreeDigest       string         `json:"treeDigest"`
	TotalFiles       int            `json:"totalFiles"`
	ReturnedFiles    int            `json:"returnedFiles"`
	NextCursor       string         `json:"nextCursor,omitempty"`
	HasMore          bool           `json:"hasMore"`
	ExcludedPatterns []string       `json:"excludedPatterns"`
	Files            []CheckoutFile `json:"files"`
}

// Checkout returns a bounded, paginated snapshot of a committed canonical source revision.
func (s *Service) Checkout(ctx context.Context, projectID string, req CheckoutRequest) (CheckoutResponse, error) {
	if err := ctx.Err(); err != nil {
		return CheckoutResponse{}, err
	}
	srcRoot, err := s.sourceRoot(projectID)
	if err != nil {
		return CheckoutResponse{}, err
	}

	maxFiles := req.MaxFiles
	if maxFiles <= 0 {
		maxFiles = DefaultCheckoutMaxFiles
	} else if maxFiles > MaxCheckoutFiles {
		maxFiles = MaxCheckoutFiles
	}

	maxBytes := req.MaxBytes
	if maxBytes <= 0 {
		maxBytes = DefaultCheckoutMaxBytes
	} else if maxBytes > MaxCheckoutBytes {
		maxBytes = MaxCheckoutBytes
	}

	unlock := s.lockRead(projectID)
	defer unlock()

	if _, statErr := os.Stat(srcRoot); errors.Is(statErr, os.ErrNotExist) {
		return CheckoutResponse{}, ErrNotFound
	}

	var resp CheckoutResponse
	err = withFileLock(srcRoot, false, func() error {
		marker, exists, rErr := resolveCommittedMarker(srcRoot)
		if rErr != nil {
			return rErr
		}
		if !exists {
			return ErrNotFound
		}

		targetRev := marker.Revision
		targetDigest := marker.TreeDigest
		if req.Revision > 0 {
			if req.Revision > marker.Revision {
				return ErrNotFound
			}
			if req.Revision == marker.Revision {
				if _, ok := verifyPreparedOrCommitted(srcRoot, targetRev, targetDigest); !ok {
					return ErrNotFound
				}
			} else {
				cm, ok := verifyProvablyCommitted(srcRoot, req.Revision)
				if !ok {
					return ErrNotFound
				}
				targetRev = req.Revision
				targetDigest = cm.TreeDigest
			}
		}

		revTree := filepath.Join(srcRoot, revisionsDirName, revDirName(targetRev), treeDirName)
		entries, _, scanErr := scanTreeEntries(revTree)
		if scanErr != nil {
			return scanErr
		}
		sort.Slice(entries, func(i, j int) bool {
			return entries[i].Path < entries[j].Path
		})

		startIdx := 0
		if cursor := strings.TrimSpace(req.Cursor); cursor != "" {
			for i, e := range entries {
				if e.Path > cursor {
					startIdx = i
					break
				}
				startIdx = len(entries)
			}
		}

		var outFiles []CheckoutFile
		var usedBytes int
		hasMore := false
		for i := startIdx; i < len(entries); i++ {
			e := entries[i]
			if len(outFiles) >= maxFiles {
				hasMore = true
				break
			}
			diskPath, jErr := SafeJoin(revTree, e.Path)
			if jErr != nil {
				continue
			}
			raw, readErr := os.ReadFile(diskPath)
			if readErr != nil {
				return readErr
			}

			var content, encoding string
			if int64(len(raw)) > MaxFileBytes {
				encoding = "omitted"
			} else if isBinaryBytes(raw) {
				content = base64.StdEncoding.EncodeToString(raw)
				encoding = "base64"
			} else {
				content = string(raw)
				encoding = "utf-8"
			}

			if len(outFiles) > 0 && usedBytes+len(content) > maxBytes {
				hasMore = true
				break
			}
			usedBytes += len(content)
			outFiles = append(outFiles, CheckoutFile{
				Path:     e.Path,
				Content:  content,
				Encoding: encoding,
				Size:     int64(len(raw)),
				SHA256:   sha256Hex(raw),
				Binary:   isBinaryBytes(raw),
			})
		}

		var nextCursor string
		if hasMore && len(outFiles) > 0 {
			nextCursor = outFiles[len(outFiles)-1].Path
		}
		if outFiles == nil {
			outFiles = []CheckoutFile{}
		}

		resp = CheckoutResponse{
			ProjectID:        projectID,
			Revision:         targetRev,
			TreeDigest:       targetDigest,
			TotalFiles:       len(entries),
			ReturnedFiles:    len(outFiles),
			NextCursor:       nextCursor,
			HasMore:          hasMore,
			ExcludedPatterns: excludedCheckoutPatterns,
			Files:            outFiles,
		}
		return nil
	})
	return resp, err
}
