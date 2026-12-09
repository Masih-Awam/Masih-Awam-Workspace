package store

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

// ErrCandidateNotFound is returned when the account has no such retained candidate.
var ErrCandidateNotFound = errors.New("assistant candidate not found")

// SaveAssistantCandidate retains a candidate. It is idempotent on (account, project, digest): saving the same
// payload again refreshes its diagnostics and lifetime without creating a duplicate. The newest
// MaxCandidatesPerProject candidates are kept per account and project.
func (r *Repo) SaveAssistantCandidate(ctx context.Context, c *domain.AssistantCandidate) error {
	now := time.Now().UTC()
	c.ExpiresAt = now.Add(domain.CandidateTTL)
	c.UpdatedAt = now
	if c.CreatedAt.IsZero() {
		c.CreatedAt = now
	}
	if err := r.q(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "account_id"}, {Name: "project_id"}, {Name: "digest"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"operation_id", "conversation_id", "approval_revision", "contract_digest", "catalog_version", "task_id", "base_revision", "status", "diagnostics", "trace_id", "updated_at", "expires_at",
		}),
	}).Create(c).Error; err != nil {
		return err
	}
	var stale []string
	if err := r.q(ctx).Model(&domain.AssistantCandidate{}).
		Where("account_id = ? AND project_id = ?", c.AccountID, c.ProjectID).
		Order("updated_at DESC, id DESC").
		Offset(domain.MaxCandidatesPerProject).
		Pluck("id", &stale).Error; err != nil {
		return err
	}
	if len(stale) > 0 {
		return r.q(ctx).Where("id IN ?", stale).Delete(&domain.AssistantCandidate{}).Error
	}
	return nil
}

// LatestAssistantCandidate returns the newest unexpired candidate of the account for the project.
func (r *Repo) LatestAssistantCandidate(ctx context.Context, accountID, projectID string) (*domain.AssistantCandidate, error) {
	var c domain.AssistantCandidate
	err := r.q(ctx).
		Where("account_id = ? AND project_id = ? AND expires_at > ?", accountID, projectID, time.Now().UTC()).
		Order("updated_at DESC, id DESC").
		First(&c).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrCandidateNotFound
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// AssistantCandidateByID returns exactly one retained candidate of the account for the project.
func (r *Repo) AssistantCandidateByID(ctx context.Context, accountID, projectID, id string) (*domain.AssistantCandidate, error) {
	var c domain.AssistantCandidate
	err := r.q(ctx).Where("id = ? AND account_id = ? AND project_id = ? AND expires_at > ?", id, accountID, projectID, time.Now().UTC()).First(&c).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrCandidateNotFound
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// DeleteAssistantCandidate removes one candidate; used after a confirmed durable commit or an authorized discard.
func (r *Repo) DeleteAssistantCandidate(ctx context.Context, accountID, projectID, id string) error {
	res := r.q(ctx).Where("id = ? AND account_id = ? AND project_id = ?", id, accountID, projectID).Delete(&domain.AssistantCandidate{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrCandidateNotFound
	}
	return nil
}

// PurgeExpiredAssistantCandidates deletes candidates past their retention and returns how many were removed.
func (r *Repo) PurgeExpiredAssistantCandidates(ctx context.Context) (int64, error) {
	res := r.q(ctx).Where("expires_at <= ?", time.Now().UTC()).Delete(&domain.AssistantCandidate{})
	return res.RowsAffected, res.Error
}
