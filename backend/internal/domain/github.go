package domain

import "time"

// GitHubConnection stores a Workspace user's per-user GitHub App OAuth connection.
// Access and refresh tokens are stored encrypted at rest and never serialized to JSON APIs.
type GitHubConnection struct {
	UserID                string     `gorm:"primaryKey;size:128"`
	GitHubUserID          int64      `gorm:"index;not null"`
	GitHubLogin           string     `gorm:"size:255;not null"`
	GitHubName            string     `gorm:"size:255;not null;default:''"`
	AvatarURL             string     `gorm:"size:2048;not null;default:''"`
	EncryptedAccessToken  string     `gorm:"type:text;not null"`
	EncryptedRefreshToken string     `gorm:"type:text;not null;default:''"`
	AccessTokenExpiresAt  *time.Time `gorm:"index"`
	RefreshTokenExpiresAt *time.Time
	Status                string `gorm:"size:32;not null;default:'connected'"`
	CreatedAt             time.Time
	UpdatedAt             time.Time
}

// GitHubProjectBinding binds a Workspace project to a specific GitHub repository and branch.
type GitHubProjectBinding struct {
	ProjectID           string     `gorm:"primaryKey;size:64" json:"projectId"`
	UserID              string     `gorm:"index;size:128;not null" json:"-"`
	GitHubUserID        int64      `gorm:"not null" json:"githubUserId"`
	InstallationID      int64      `gorm:"not null;default:0" json:"installationId"`
	RepoID              int64      `gorm:"index;not null" json:"repoId"`
	Owner               string     `gorm:"size:255;not null" json:"owner"`
	RepoName            string     `gorm:"size:255;not null" json:"repoName"`
	FullName            string     `gorm:"size:512;not null" json:"fullName"`
	Private             bool       `gorm:"not null;default:true" json:"private"`
	DefaultBranch       string     `gorm:"size:255;not null;default:'main'" json:"defaultBranch"`
	Branch              string     `gorm:"size:255;not null;default:'main'" json:"branch"`
	LastSyncedCommitSHA string     `gorm:"size:64;not null;default:''" json:"lastSyncedCommitSha"`
	LastSyncedLocalRev  int64      `gorm:"not null;default:0" json:"lastSyncedLocalRev"`
	LastSyncedDigest    string     `gorm:"size:128;not null;default:''" json:"lastSyncedDigest,omitempty"`
	LastSyncedAt        *time.Time `json:"lastSyncedAt,omitempty"`
	ManagedPaths        []string   `gorm:"serializer:json;type:text" json:"managedPaths,omitempty"`
	LinkIntent          string     `gorm:"size:32;not null;default:'sync'" json:"linkIntent,omitempty"`
	IncludeGenerated    bool       `gorm:"not null;default:false" json:"includeGenerated"`
	Status              string     `gorm:"size:32;not null;default:'linked'" json:"status"`
	LastError           string     `gorm:"type:text;not null;default:''" json:"lastError,omitempty"`
	CreatedAt           time.Time  `json:"createdAt"`
	UpdatedAt           time.Time  `json:"updatedAt"`
}

// GitHubOperationAudit records an audited GitHub source-control operation without secrets.
type GitHubOperationAudit struct {
	ID               string    `gorm:"primaryKey;size:36" json:"id"`
	ProjectID        string    `gorm:"index;size:64;not null" json:"projectId"`
	UserID           string    `gorm:"index;size:128;not null" json:"-"`
	ActorID          string    `gorm:"size:128;not null" json:"actorId"`
	CredentialID     string    `gorm:"size:128;not null;default:''" json:"credentialId,omitempty"`
	Operation        string    `gorm:"size:64;not null" json:"operation"`
	RepoID           int64     `gorm:"not null;default:0" json:"repoId"`
	Branch           string    `gorm:"size:255;not null;default:''" json:"branch"`
	LocalRev         int64     `gorm:"not null;default:0" json:"localRevision"`
	RemoteHeadBefore string    `gorm:"size:64;not null;default:''" json:"remoteHeadBefore,omitempty"`
	RemoteHeadAfter  string    `gorm:"size:64;not null;default:''" json:"remoteHeadAfter,omitempty"`
	Status           string    `gorm:"size:32;not null" json:"status"`
	Message          string    `gorm:"type:text;not null;default:''" json:"message,omitempty"`
	CreatedAt        time.Time `json:"createdAt"`
}
