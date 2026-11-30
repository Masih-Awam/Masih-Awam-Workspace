package domain

import "time"

const (
	QueryStatusOK      = "ok"
	QueryStatusError   = "error"
	QueryStatusBlocked = "blocked"
)

// QueryHistory records one SQL query execution from the DB client console.
type QueryHistory struct {
	ID           string    `gorm:"primaryKey;size:64"`
	ProjectID    string    `gorm:"index;size:64;not null"`
	ExecutedBy   string    `gorm:"size:255;not null"`
	Engine       string    `gorm:"size:32;not null"`
	Schema       string    `gorm:"size:64"`
	SQL          string    `gorm:"type:text;not null"`
	ReadOnly     bool      `gorm:"not null"`
	Status       string    `gorm:"size:32;not null"`
	RowCount     int       `gorm:"not null"`
	RowsAffected int64     `gorm:"not null"`
	DurationMs   int64     `gorm:"not null"`
	ErrorMessage string    `gorm:"type:text"`
	CreatedAt    time.Time `gorm:"index"`
}
