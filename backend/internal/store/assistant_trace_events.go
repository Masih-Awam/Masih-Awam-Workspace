package store

import (
	"context"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

// AppendAssistantTraceEvents stores stage events of one trace for the account, continuing its sequence. It never
// exceeds MaxTraceEventsPerTrace: beyond it nothing is stored and the caller learns that (stored < len(events)).
func (r *Repo) AppendAssistantTraceEvents(ctx context.Context, accountID, traceID string, events []domain.AssistantTraceEvent) (int, error) {
	// Retention is bounded on every write: events past their lifetime are removed.
	if err := r.q(ctx).Where("expires_at <= ?", time.Now().UTC()).Delete(&domain.AssistantTraceEvent{}).Error; err != nil {
		return 0, err
	}
	var count int64
	if err := r.q(ctx).Model(&domain.AssistantTraceEvent{}).Where("account_id = ? AND trace_id = ?", accountID, traceID).Count(&count).Error; err != nil {
		return 0, err
	}
	room := domain.MaxTraceEventsPerTrace - int(count)
	if room <= 0 {
		return 0, nil
	}
	if len(events) > room {
		events = events[:room]
	}
	now := time.Now().UTC()
	for i := range events {
		events[i].ID = 0
		events[i].AccountID = accountID
		events[i].TraceID = traceID
		events[i].Seq = int(count) + i + 1
		events[i].CreatedAt = now
		events[i].ExpiresAt = now.Add(domain.TraceEventTTL)
	}
	if len(events) == 0 {
		return 0, nil
	}
	if err := r.q(ctx).Create(&events).Error; err != nil {
		return 0, err
	}
	return len(events), nil
}

// AssistantTraceEvents returns the unexpired stage events of one trace of the account, in order.
func (r *Repo) AssistantTraceEvents(ctx context.Context, accountID, traceID string) ([]domain.AssistantTraceEvent, error) {
	var out []domain.AssistantTraceEvent
	err := r.q(ctx).Where("account_id = ? AND trace_id = ? AND expires_at > ?", accountID, traceID, time.Now().UTC()).Order("seq ASC").Find(&out).Error
	return out, err
}
