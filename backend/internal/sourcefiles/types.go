package sourcefiles

import (
	"errors"
	"fmt"
	"time"
)

const (
	MaxFileBytes         int64 = 1 << 20  // 1 MiB per file
	MaxProjectBytes      int64 = 50 << 20 // 50 MiB total canonical source
	MaxFilesPerProject   int   = 2000
	MaxOpsPerChangeset   int   = 200
	MaxSearchMatches     int   = 200
	MaxRetainedRevisions int   = 50
)

var (
	ErrInvalidPath      = errors.New("invalid file path")
	ErrPathEscape       = errors.New("path escapes project root")
	ErrNotFound         = errors.New("file or revision not found")
	ErrRevisionConflict = errors.New("source revision conflict")
	ErrStorageLimit     = errors.New("project source storage limit exceeded")
	ErrFileTooLarge     = errors.New("file exceeds maximum size limit")
	ErrEmptyChangeset   = errors.New("changeset has no operations")
	ErrInvalidOp        = errors.New("invalid changeset operation")
	ErrCorruptState     = errors.New("corrupt source revision state")
)

// RevisionConflictError reports expected vs current revision when OCC fails.
type RevisionConflictError struct {
	ProjectID         string
	Expected          int64
	Current           int64
	CurrentTreeDigest string
}

func (e *RevisionConflictError) Error() string {
	return fmt.Sprintf("source revision conflict for %q: expected %d, current %d", e.ProjectID, e.Expected, e.Current)
}

func (e *RevisionConflictError) Unwrap() error {
	return ErrRevisionConflict
}

// FileEntry describes one canonical file in a project's source tree or revision.
type FileEntry struct {
	Path      string    `json:"path"`
	Size      int64     `json:"size"`
	SHA256    string    `json:"sha256"`
	Binary    bool      `json:"binary,omitempty"`
	UpdatedAt time.Time `json:"updatedAt,omitempty"`
}

// FileContent holds bounded file contents read from canonical source or a historical revision.
type FileContent struct {
	Path      string `json:"path"`
	Content   string `json:"content"`
	Binary    bool   `json:"binary"`
	Truncated bool   `json:"truncated"`
	Size      int64  `json:"size"`
	SHA256    string `json:"sha256"`
	Revision  int64  `json:"revision"`
}

// ChangeOp describes a single atomic file mutation within a ChangesetRequest.
type ChangeOp struct {
	Op      string `json:"op"` // "upsert" | "delete" | "rename"
	Path    string `json:"path"`
	OldPath string `json:"oldPath,omitempty"`
	Content string `json:"content,omitempty"`
}

// ChangesetRequest applies one or more file operations atomically at an expected revision.
type ChangesetRequest struct {
	ExpectedRevision int64      `json:"expectedRevision"`
	Message          string     `json:"message"`
	Author           string     `json:"author,omitempty"`
	Source           string     `json:"source,omitempty"` // "http" | "mcp"
	Ops              []ChangeOp `json:"ops"`
}

// RevisionMeta summarizes a committed canonical source revision.
type RevisionMeta struct {
	Revision     int64     `json:"revision"`
	TreeDigest   string    `json:"treeDigest"`
	Message      string    `json:"message"`
	Author       string    `json:"author,omitempty"`
	Source       string    `json:"source,omitempty"`
	ChangedPaths []string  `json:"changedPaths,omitempty"`
	FileCount    int       `json:"fileCount"`
	TotalBytes   int64     `json:"totalBytes"`
	CommittedAt  time.Time `json:"committedAt"`
}

// TreeResponse returns the canonical source file tree and current revision metadata.
type TreeResponse struct {
	ProjectID  string      `json:"projectId"`
	Revision   int64       `json:"revision"`
	TreeDigest string      `json:"treeDigest"`
	FileCount  int         `json:"fileCount"`
	TotalBytes int64       `json:"totalBytes"`
	Files      []FileEntry `json:"files"`
}

// SearchMatch represents a bounded text match inside canonical project source.
type SearchMatch struct {
	Path    string `json:"path"`
	Line    int    `json:"line"`
	Column  int    `json:"column"`
	Preview string `json:"preview"`
}

// FileDiff holds a unified diff for one changed file between two revisions.
type FileDiff struct {
	Path       string `json:"path"`
	Status     string `json:"status"` // "added" | "modified" | "deleted"
	Binary     bool   `json:"binary,omitempty"`
	Unified    string `json:"unified,omitempty"`
	BeforeHash string `json:"beforeHash,omitempty"`
	AfterHash  string `json:"afterHash,omitempty"`
}

// DiffResponse summarizes all differences between FromRevision and ToRevision.
type DiffResponse struct {
	ProjectID    string     `json:"projectId"`
	FromRevision int64      `json:"fromRevision"`
	ToRevision   int64      `json:"toRevision"`
	Files        []FileDiff `json:"files"`
}
