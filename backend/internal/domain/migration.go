package domain

import "time"

const (
	MigrationPending    = "pending"
	MigrationApplied    = "applied"
	MigrationFailed     = "failed"
	MigrationRolledBack = "rolled_back"
)

// MigrationJournal records one 1-Click Publish execution and its rollback SQL/snapshot for a project.
// Ref: Compensating Transaction Pattern — pending record is persisted before external DDL execution.
type MigrationJournal struct {
	ID              string `gorm:"primaryKey;size:64"`
	ProjectID       string `gorm:"index;uniqueIndex:idx_project_version;size:64;not null"`
	Version         int    `gorm:"uniqueIndex:idx_project_version;not null"`
	Status          string `gorm:"size:32;not null"`
	PlanFingerprint string `gorm:"size:64;index"`
	Summary         string `gorm:"size:500;not null"`
	PublishedBy     string `gorm:"size:255;not null"`
	Engine          string `gorm:"size:32;not null"`
	StatementsJSON  string `gorm:"type:text;not null"`
	SnapshotJSON    string `gorm:"type:text;not null"`
	ErrorMessage    string `gorm:"type:text"`
	RolledBackAt    *time.Time
	RolledBackBy    string `gorm:"size:255"`
	CreatedAt       time.Time
}
