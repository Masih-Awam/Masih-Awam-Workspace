package domain

import "time"

// GitHubStagedEntry stores a durable, content-pinned staged file or deletion
// scoped to a user, project, repository binding, and branch.
type GitHubStagedEntry struct {
	ID            string    `gorm:"primaryKey;size:36" json:"id"`
	ProjectID     string    `gorm:"uniqueIndex:idx_gh_staged_scope,priority:1;size:64;not null" json:"projectId"`
	UserID        string    `gorm:"uniqueIndex:idx_gh_staged_scope,priority:2;size:128;not null" json:"-"`
	RepoID        int64     `gorm:"uniqueIndex:idx_gh_staged_scope,priority:3;not null" json:"repoId"`
	Branch        string    `gorm:"uniqueIndex:idx_gh_staged_scope,priority:4;size:255;not null" json:"branch"`
	Path          string    `gorm:"uniqueIndex:idx_gh_staged_scope,priority:5;size:512;not null" json:"path"`
	ChangeKind    string    `gorm:"size:16;not null" json:"changeKind"` // "added" | "modified" | "deleted"
	ContentB64    string    `gorm:"type:text;not null;default:''" json:"-"`
	ContentSHA256 string    `gorm:"size:64;not null;default:''" json:"contentSha256"`
	SizeBytes     int64     `gorm:"not null;default:0" json:"sizeBytes"`
	Binary        bool      `gorm:"not null;default:false" json:"binary"`
	SourceRev     int64     `gorm:"not null;default:0" json:"sourceRevision"`
	StagedAt      time.Time `json:"stagedAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

// GitHubLocalCommit stores an immutable local Workspace commit awaiting push to GitHub
// (or already mapped to its resulting remote GitHub commit SHA).
type GitHubLocalCommit struct {
	ID                     string     `gorm:"primaryKey;size:64" json:"id"`
	ProjectID              string     `gorm:"index:idx_gh_local_commit_scope,priority:1;size:64;not null" json:"projectId"`
	UserID                 string     `gorm:"index:idx_gh_local_commit_scope,priority:2;size:128;not null" json:"-"`
	RepoID                 int64      `gorm:"index:idx_gh_local_commit_scope,priority:3;not null" json:"repoId"`
	Branch                 string     `gorm:"index:idx_gh_local_commit_scope,priority:4;size:255;not null" json:"branch"`
	Seq                    int64      `gorm:"index:idx_gh_local_commit_scope,priority:5;not null" json:"seq"`
	ParentLocalID          string     `gorm:"size:64;not null;default:''" json:"parentLocalId,omitempty"`
	BaseRemoteSHA          string     `gorm:"size:64;not null;default:''" json:"baseRemoteSha,omitempty"`
	Message                string     `gorm:"type:text;not null" json:"message"`
	AuthorName             string     `gorm:"size:255;not null;default:''" json:"authorName"`
	AuthorEmail            string     `gorm:"size:255;not null;default:''" json:"authorEmail"`
	AuthorLogin            string     `gorm:"size:255;not null;default:''" json:"authorLogin"`
	FilesJSON              string     `gorm:"type:text;not null" json:"-"`
	FileCount              int        `gorm:"not null;default:0" json:"fileCount"`
	ContentDigest          string     `gorm:"size:64;not null" json:"contentDigest"`
	SourceRev              int64      `gorm:"not null;default:0" json:"sourceRevision"`
	Status                 string     `gorm:"size:16;not null;default:'pending'" json:"status"` // "pending" | "pushing" | "recovery_required" | "pushed"
	PushOpID               string     `gorm:"size:64;not null;default:''" json:"pushOpId,omitempty"`
	PushBaseRemoteSHA      string     `gorm:"size:64;not null;default:''" json:"pushBaseRemoteSha,omitempty"`
	PushCandidateRemoteSHA string     `gorm:"size:64;not null;default:''" json:"pushCandidateRemoteSha,omitempty"`
	RemoteCommitSHA        string     `gorm:"size:64;not null;default:''" json:"remoteCommitSha,omitempty"`
	RemoteHTMLURL          string     `gorm:"size:1024;not null;default:''" json:"remoteHtmlUrl,omitempty"`
	LastError              string     `gorm:"type:text;not null;default:''" json:"lastError,omitempty"`
	CreatedAt              time.Time  `json:"createdAt"`
	PushedAt               *time.Time `json:"pushedAt,omitempty"`
}
