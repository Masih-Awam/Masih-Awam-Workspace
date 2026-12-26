package store

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

// ListGitHubStagedEntries returns durable staged entries for a user/project/repo/branch ordered by path.
func (r *Repo) ListGitHubStagedEntries(ctx context.Context, projectID, userID string, repoID int64, branch string) ([]domain.GitHubStagedEntry, error) {
	var out []domain.GitHubStagedEntry
	err := r.q(ctx).
		Where("project_id = ? AND user_id = ? AND repo_id = ? AND branch = ?", projectID, userID, repoID, branch).
		Order("path ASC").
		Find(&out).Error
	return out, err
}

// UpsertGitHubStagedEntry inserts or updates a durable staged snapshot entry.
func (r *Repo) UpsertGitHubStagedEntry(ctx context.Context, entry *domain.GitHubStagedEntry) error {
	return r.q(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{
			{Name: "project_id"},
			{Name: "user_id"},
			{Name: "repo_id"},
			{Name: "branch"},
			{Name: "path"},
		},
		DoUpdates: clause.AssignmentColumns([]string{
			"change_kind", "content_b64", "content_sha256", "size_bytes", "binary", "source_rev", "updated_at",
		}),
	}).Create(entry).Error
}

// DeleteGitHubStagedEntry removes a single staged entry.
func (r *Repo) DeleteGitHubStagedEntry(ctx context.Context, projectID, userID string, repoID int64, branch, filePath string) error {
	return r.q(ctx).
		Where("project_id = ? AND user_id = ? AND repo_id = ? AND branch = ? AND path = ?", projectID, userID, repoID, branch, filePath).
		Delete(&domain.GitHubStagedEntry{}).Error
}

// ClearGitHubStagedEntries clears all staged entries for a user/project/repo/branch.
func (r *Repo) ClearGitHubStagedEntries(ctx context.Context, projectID, userID string, repoID int64, branch string) error {
	return r.q(ctx).
		Where("project_id = ? AND user_id = ? AND repo_id = ? AND branch = ?", projectID, userID, repoID, branch).
		Delete(&domain.GitHubStagedEntry{}).Error
}

// ListGitHubLocalCommits lists local commits for a scope ordered by ascending seq.
func (r *Repo) ListGitHubLocalCommits(ctx context.Context, projectID, userID string, repoID int64, branch, statusFilter string) ([]domain.GitHubLocalCommit, error) {
	q := r.q(ctx).Where("project_id = ? AND user_id = ? AND repo_id = ? AND branch = ?", projectID, userID, repoID, branch)
	if statusFilter != "" {
		q = q.Where("status = ?", statusFilter)
	}
	var out []domain.GitHubLocalCommit
	if err := q.Order("seq ASC").Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

// GetGitHubLocalCommit returns a single local commit owned by projectID and userID.
func (r *Repo) GetGitHubLocalCommit(ctx context.Context, projectID, userID, commitID string) (*domain.GitHubLocalCommit, error) {
	var out domain.GitHubLocalCommit
	if err := r.q(ctx).Where("id = ? AND project_id = ? AND user_id = ?", commitID, projectID, userID).First(&out).Error; err != nil {
		return nil, notFound(err)
	}
	return &out, nil
}

// NextGitHubLocalCommitSeq returns the next monotonic sequence number for a branch's local commit ledger.
func (r *Repo) NextGitHubLocalCommitSeq(ctx context.Context, projectID, userID string, repoID int64, branch string) (int64, error) {
	var maxSeq int64
	err := r.q(ctx).
		Model(&domain.GitHubLocalCommit{}).
		Select("COALESCE(MAX(seq), 0)").
		Where("project_id = ? AND user_id = ? AND repo_id = ? AND branch = ?", projectID, userID, repoID, branch).
		Scan(&maxSeq).Error
	if err != nil {
		return 0, err
	}
	return maxSeq + 1, nil
}

// CreateGitHubLocalCommit persists a new durable local commit record.
func (r *Repo) CreateGitHubLocalCommit(ctx context.Context, commit *domain.GitHubLocalCommit) error {
	return r.q(ctx).Create(commit).Error
}

// ListUnresolvedGitHubLocalCommits lists pending, pushing, or recovery_required local commits ordered by ascending seq.
func (r *Repo) ListUnresolvedGitHubLocalCommits(ctx context.Context, projectID, userID string, repoID int64, branch string) ([]domain.GitHubLocalCommit, error) {
	var out []domain.GitHubLocalCommit
	if err := r.q(ctx).
		Where("project_id = ? AND user_id = ? AND repo_id = ? AND branch = ? AND status IN ?", projectID, userID, repoID, branch, []string{"pending", "pushing", "recovery_required"}).
		Order("seq ASC").
		Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

// HasUnresolvedGitHubScStateForProject counts unresolved staged entries and unpushed local commits for projectID.
func (r *Repo) HasUnresolvedGitHubScStateForProject(ctx context.Context, projectID string) (stagedCount int64, pendingCount int64, err error) {
	if err := r.q(ctx).Model(&domain.GitHubStagedEntry{}).Where("project_id = ?", projectID).Count(&stagedCount).Error; err != nil {
		return 0, 0, err
	}
	if err := r.q(ctx).Model(&domain.GitHubLocalCommit{}).Where("project_id = ? AND status != ?", projectID, "pushed").Count(&pendingCount).Error; err != nil {
		return 0, 0, err
	}
	return stagedCount, pendingCount, nil
}

// MarkGitHubLocalCommitPushing records an in-flight push operation identity and base remote head before remote write.
func (r *Repo) MarkGitHubLocalCommitPushing(ctx context.Context, commitID, pushOpID, baseRemoteSHA string) error {
	return r.q(ctx).
		Model(&domain.GitHubLocalCommit{}).
		Where("id = ?", commitID).
		Updates(map[string]any{
			"status":                    "pushing",
			"push_op_id":                pushOpID,
			"push_base_remote_sha":      baseRemoteSHA,
			"push_candidate_remote_sha": "",
			"last_error":                "",
		}).Error
}

// MarkGitHubLocalCommitRecoveryRequired records an explicit recovery_required state retaining local snapshots.
func (r *Repo) MarkGitHubLocalCommitRecoveryRequired(ctx context.Context, commitID, candidateRemoteSHA, errMsg string) error {
	return r.q(ctx).
		Model(&domain.GitHubLocalCommit{}).
		Where("id = ?", commitID).
		Updates(map[string]any{
			"status":                    "recovery_required",
			"push_candidate_remote_sha": candidateRemoteSHA,
			"last_error":                errMsg,
		}).Error
}

// MarkGitHubLocalCommitPendingWithError resets a pre-write failed commit back to pending with its sanitized error.
func (r *Repo) MarkGitHubLocalCommitPendingWithError(ctx context.Context, commitID, errMsg string) error {
	return r.q(ctx).
		Model(&domain.GitHubLocalCommit{}).
		Where("id = ?", commitID).
		Updates(map[string]any{
			"status":                    "pending",
			"push_op_id":                "",
			"push_base_remote_sha":      "",
			"push_candidate_remote_sha": "",
			"last_error":                errMsg,
		}).Error
}

// MarkGitHubLocalCommitPushed records the resolved GitHub commit SHA and URL after a successful remote push.
func (r *Repo) MarkGitHubLocalCommitPushed(ctx context.Context, commitID, remoteSHA, remoteURL string, pushedAt time.Time) error {
	return r.q(ctx).
		Model(&domain.GitHubLocalCommit{}).
		Where("id = ?", commitID).
		Updates(map[string]any{
			"status":                    "pushed",
			"push_op_id":                "",
			"push_base_remote_sha":      "",
			"push_candidate_remote_sha": "",
			"remote_commit_sha":         remoteSHA,
			"remote_html_url":           remoteURL,
			"last_error":                "",
			"pushed_at":                 pushedAt,
		}).Error
}

// MarkGitHubLocalCommitFailed records the sanitized failure reason on a pending commit without losing it.
func (r *Repo) MarkGitHubLocalCommitFailed(ctx context.Context, commitID, errMsg string) error {
	return r.q(ctx).
		Model(&domain.GitHubLocalCommit{}).
		Where("id = ?", commitID).
		Updates(map[string]any{
			"last_error": errMsg,
		}).Error
}

// DeleteGitHubScStateForProject removes all durable staged entries and local commits for projectID.
func (r *Repo) DeleteGitHubScStateForProject(ctx context.Context, projectID string) error {
	if err := r.q(ctx).Where("project_id = ?", projectID).Delete(&domain.GitHubStagedEntry{}).Error; err != nil {
		return err
	}
	return r.q(ctx).Where("project_id = ?", projectID).Delete(&domain.GitHubLocalCommit{}).Error
}

// StageEntriesTx atomically upserts all staged entries inside a single database transaction.
func (r *Repo) StageEntriesTx(ctx context.Context, entries []*domain.GitHubStagedEntry) error {
	if len(entries) == 0 {
		return nil
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txRepo := &Repo{db: tx}
		for _, entry := range entries {
			if err := txRepo.UpsertGitHubStagedEntry(ctx, entry); err != nil {
				return err
			}
		}
		return nil
	})
}

// CommitLocalTx atomically persists a durable local commit and clears staged entries for its scope.
func (r *Repo) CommitLocalTx(ctx context.Context, commit *domain.GitHubLocalCommit) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txRepo := &Repo{db: tx}
		if err := txRepo.CreateGitHubLocalCommit(ctx, commit); err != nil {
			return err
		}
		return txRepo.ClearGitHubStagedEntries(ctx, commit.ProjectID, commit.UserID, commit.RepoID, commit.Branch)
	})
}

// MarkCommitPushedAndAdvanceBindingTx atomically marks a local commit pushed and advances the project binding.
func (r *Repo) MarkCommitPushedAndAdvanceBindingTx(ctx context.Context, commitID, remoteSHA, remoteURL string, pushedAt time.Time, binding *domain.GitHubProjectBinding) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txRepo := &Repo{db: tx}
		if err := txRepo.MarkGitHubLocalCommitPushed(ctx, commitID, remoteSHA, remoteURL, pushedAt); err != nil {
			return err
		}
		return txRepo.UpsertGitHubBinding(ctx, binding)
	})
}

// DeleteGitHubBindingAndScStateTx atomically deletes the project binding, staged entries, and local commits.
func (r *Repo) DeleteGitHubBindingAndScStateTx(ctx context.Context, projectID string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txRepo := &Repo{db: tx}
		if err := txRepo.DeleteGitHubScStateForProject(ctx, projectID); err != nil {
			return err
		}
		return txRepo.DeleteGitHubBinding(ctx, projectID)
	})
}
