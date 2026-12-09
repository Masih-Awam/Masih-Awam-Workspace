package domain

import "time"

// NexusLink connects a Workspace account to the person's Masih Awam account on Nexus, so the Workspace assistant
// can chat as them. The tokens are sealed (AES-256-GCM) before they reach the database and never reach the browser.
type NexusLink struct {
	UserID          string `gorm:"primaryKey;size:36"`
	Subject         string `gorm:"size:64;not null"`
	Email           string `gorm:"size:255;not null"`
	AccessSealed    string `gorm:"type:text;not null"`
	RefreshSealed   string `gorm:"type:text;not null"`
	AccessExpiresAt time.Time
	// Version provides optimistic concurrency control across refresh, OAuth callback, and disconnect.
	Version   int64 `gorm:"not null;default:1"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

// NexusLinkGeneration tracks a durable per-user monotonic generation counter that is never
// deleted on disconnect, preventing ABA version resets and invalidating stale OAuth callbacks.
type NexusLinkGeneration struct {
	UserID     string `gorm:"primaryKey;size:36"`
	Generation int64  `gorm:"not null;default:0"`
}
