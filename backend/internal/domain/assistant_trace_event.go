package domain

import "time"

const (
	// MaxTraceEventsPerRequest bounds one batch of stage events.
	MaxTraceEventsPerRequest = 50
	// MaxTraceEventsPerTrace bounds the events one trace keeps.
	MaxTraceEventsPerTrace = 500
	// TraceEventTTL is how long stage events are retained.
	TraceEventTTL = 14 * 24 * time.Hour
)

// AssistantTraceEvent is one Workspace-side stage of an assistant operation (parse, compile, apply, save, tests,
// codegen, UI outcome), joined to the Nexus trace by the W3C trace id so one lookup shows the whole operation.
type AssistantTraceEvent struct {
	ID        uint   `gorm:"primaryKey;autoIncrement"`
	AccountID string `gorm:"index:idx_trace_event_scope,priority:1;size:64;not null"`
	TraceID   string `gorm:"index:idx_trace_event_scope,priority:2;size:32;not null"`
	Seq       int    `gorm:"not null"`
	Stage     string `gorm:"size:48;not null"`
	Status    string `gorm:"size:12;not null"`
	Code      string `gorm:"size:64"`
	Detail    string `gorm:"size:400"`
	// Revision is the server revision of the saved project the stage ran against, when one applies.
	Revision  string `gorm:"size:64"`
	CreatedAt time.Time
	ExpiresAt time.Time `gorm:"index"`
}
