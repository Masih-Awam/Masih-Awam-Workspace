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
	ProjectID           string     `gorm:"primaryKey;size:64"`
	UserID              string     `gorm:"index;size:128;not null"`
	GitHubUserID        int64      `gorm:"not null"`
	InstallationID      int64      `gorm:"not null;default:0"`
	RepoID              int64      `gorm:"index;not null"`
	Owner               string     `gorm:"size:255;not null"`
	RepoName            string     `gorm:"size:255;not null"`
	FullName            string     `gorm:"size:512;not null"`
	Private             bool       `gorm:"not null;default:true"`
	DefaultBranch       string     `gorm:"size:255;not null;default:'main'"`
	Branch              string     `gorm:"size:255;not null;default:'main'"`
	LastSyncedCommitSHA string     `gorm:"size:64;not null;default:''"`
	LastSyncedLocalRev  int64      `gorm:"not null;default:0"`
	LastSyncedDigest    string     `gorm:"size:128;not null;default:''"`
	LastSyncedAt        *time.Time
	IncludeGenerated    bool   `gorm:"not null;default:false"`
	Status              string `gorm:"size:32;not null;default:'linked'"`
	LastError           string `gorm:"type:text;not null;default:''"`
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

// GitHubOperationAudit records an audited GitHub source-control operation without secrets.
type GitHubOperationAudit struct {
	ID               string `gorm:"primaryKey;size:36"`
	ProjectID        string `gorm:"index;size:64;not null"`
	UserID           string `gorm:"index;size:128;not null"`
	ActorID          string `gorm:"size:128;not null"`
	CredentialID     string `gorm:"size:128;not null;default:''"`
	Operation        string `gorm:"size:64;not null"`
	RepoID           int64  `gorm:"not null;default:0"`
	Branch           string `gorm:"size:255;not null;default:''"`
	LocalRev         int64  `gorm:"not null;default:0"`
	RemoteHeadBefore string `gorm:"size:64;not null;default:''"`
	RemoteHeadAfter  string `gorm:"size:64;not null;default:''"`
	Status           string `gorm:"size:32;not null"`
	Message          string `gorm:"type:text;not null;default:''"`
	CreatedAt        time.Time
}
