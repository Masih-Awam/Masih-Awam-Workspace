package store

import (
	"context"
	"time"

	"gorm.io/gorm"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

// SaveDocument keeps a document. One with the same identity (account, conversation, kind, name) is replaced in place,
// keeping its id and creation time; a new one is refused with ErrLibraryFull once the account keeps the maximum.
func (r *Repo) SaveDocument(ctx context.Context, d *domain.Document) (*domain.Document, error) {
	var saved domain.Document
	err := r.q(ctx).Transaction(func(tx *gorm.DB) error {
		var existing domain.Document
		found := tx.
			Where("account_id = ? AND conversation_id = ? AND message_id = ? AND kind = ? AND name = ?", d.AccountID, d.ConversationID, d.MessageID, d.Kind, d.Name).
			Limit(1).Find(&existing)
		if found.Error != nil {
			return found.Error
		}
		if found.RowsAffected > 0 {
			existing.ProjectID = d.ProjectID
			existing.Title = d.Title
			existing.MimeType = d.MimeType
			existing.Content = d.Content
			existing.Data = d.Data
			existing.UpdatedAt = time.Now()
			if err := tx.Save(&existing).Error; err != nil {
				return err
			}
			saved = existing
			return nil
		}
		var n int64
		if err := tx.Model(&domain.Document{}).Where("account_id = ?", d.AccountID).Count(&n).Error; err != nil {
			return err
		}
		if n >= domain.MaxDocumentsPerAccount {
			return domain.ErrLibraryFull
		}
		if err := tx.Create(d).Error; err != nil {
			return err
		}
		saved = *d
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &saved, nil
}

// ListDocuments returns the account's documents, most recently written first, without their text.
func (r *Repo) ListDocuments(ctx context.Context, accountID string, filter domain.DocumentFilter, limit int) ([]domain.DocumentSummary, error) {
	if limit <= 0 || limit > domain.MaxDocumentsPerAccount {
		limit = domain.MaxDocumentsPerAccount
	}
	q := r.q(ctx).Model(&domain.Document{}).
		Select("id, conversation_id, message_id, kind, name, project_id, title, mime_type, LENGTH(content) AS size, created_at, updated_at").
		Where("account_id = ?", accountID)
	if filter.ProjectID != "" {
		q = q.Where("project_id = ?", filter.ProjectID)
	}
	if filter.ConversationID != "" {
		q = q.Where("conversation_id = ?", filter.ConversationID)
	}
	if filter.Kind != "" {
		q = q.Where("kind = ?", filter.Kind)
	}
	var out []domain.DocumentSummary
	err := q.Order("updated_at DESC, id").Limit(limit).Scan(&out).Error
	return out, err
}

// DocumentByID returns one of the account's documents, or ErrNotFound (also for another account's).
func (r *Repo) DocumentByID(ctx context.Context, accountID, id string) (*domain.Document, error) {
	var d domain.Document
	if err := r.q(ctx).Where("account_id = ? AND id = ?", accountID, id).First(&d).Error; err != nil {
		return nil, notFound(err)
	}
	return &d, nil
}

// DeleteDocument removes one of the account's documents, or returns ErrNotFound.
func (r *Repo) DeleteDocument(ctx context.Context, accountID, id string) error {
	res := r.q(ctx).Where("account_id = ? AND id = ?", accountID, id).Delete(&domain.Document{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return domain.ErrNotFound
	}
	return nil
}
