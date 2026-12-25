package store

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

// Repo implements the persistence needs of the oidc package.
type Repo struct{ db *gorm.DB }

func NewRepo(db *gorm.DB) *Repo { return &Repo{db: db} }

func (r *Repo) q(ctx context.Context) *gorm.DB { return r.db.WithContext(ctx) }

func notFound(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return domain.ErrNotFound
	}
	return err
}

// Users

func (r *Repo) UserByEmail(ctx context.Context, email string) (*domain.User, error) {
	var u domain.User
	if err := r.q(ctx).Where("email = ?", email).First(&u).Error; err != nil {
		return nil, notFound(err)
	}
	return &u, nil
}

func (r *Repo) UserByID(ctx context.Context, id string) (*domain.User, error) {
	var u domain.User
	if err := r.q(ctx).Where("id = ?", id).First(&u).Error; err != nil {
		return nil, notFound(err)
	}
	return &u, nil
}

func (r *Repo) CountUsers(ctx context.Context) (int64, error) {
	var n int64
	err := r.q(ctx).Model(&domain.User{}).Count(&n).Error
	return n, err
}

func (r *Repo) CreateUser(ctx context.Context, u *domain.User) error {
	return r.q(ctx).Create(u).Error
}

// CreateInitialUser atomically creates u only when zero users exist in the database.
// Concurrent or subsequent attempts return domain.ErrConflict.
func (r *Repo) CreateInitialUser(ctx context.Context, u *domain.User) error {
	return r.q(ctx).Transaction(func(tx *gorm.DB) error {
		var n int64
		if err := tx.Model(&domain.User{}).Count(&n).Error; err != nil {
			return err
		}
		if n > 0 {
			return domain.ErrConflict
		}
		return tx.Create(u).Error
	})
}

func (r *Repo) UpdateUserPasswordHash(ctx context.Context, email, hash string) error {
	res := r.q(ctx).Model(&domain.User{}).Where("email = ?", email).Update("password_hash", hash)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// Clients

func (r *Repo) ClientByID(ctx context.Context, id string) (*domain.Client, error) {
	var c domain.Client
	if err := r.q(ctx).Where("id = ?", id).First(&c).Error; err != nil {
		return nil, notFound(err)
	}
	return &c, nil
}

// UpsertClient inserts the client or overwrites its mutable fields.
func (r *Repo) UpsertClient(ctx context.Context, c *domain.Client) error {
	return r.q(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "id"}},
		DoUpdates: clause.AssignmentColumns([]string{"name", "secret_hash", "redirect_uris", "post_logout_uris", "updated_at"}),
	}).Create(c).Error
}

// Sessions

func (r *Repo) CreateSession(ctx context.Context, s *domain.Session) error {
	return r.q(ctx).Create(s).Error
}

func (r *Repo) SessionByHash(ctx context.Context, hash string) (*domain.Session, error) {
	var s domain.Session
	if err := r.q(ctx).Where("id_hash = ?", hash).First(&s).Error; err != nil {
		return nil, notFound(err)
	}
	return &s, nil
}

func (r *Repo) DeleteSession(ctx context.Context, hash string) error {
	return r.q(ctx).Where("id_hash = ?", hash).Delete(&domain.Session{}).Error
}

func (r *Repo) DeleteUserSessions(ctx context.Context, userID string) error {
	return r.q(ctx).Where("user_id = ?", userID).Delete(&domain.Session{}).Error
}

// Authorization codes

func (r *Repo) CreateAuthCode(ctx context.Context, c *domain.AuthCode) error {
	return r.q(ctx).Create(c).Error
}

// ConsumeAuthCode marks the code used. It returns the row even on ErrReused so the caller can revoke what the
// first redemption produced.
func (r *Repo) ConsumeAuthCode(ctx context.Context, hash string) (*domain.AuthCode, error) {
	var c domain.AuthCode
	err := r.q(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("code_hash = ?", hash).First(&c).Error; err != nil {
			return notFound(err)
		}
		res := tx.Model(&domain.AuthCode{}).Where("code_hash = ? AND used = ?", hash, false).Update("used", true)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return domain.ErrReused
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, domain.ErrReused) {
			return &c, err
		}
		return nil, err
	}
	return &c, nil
}

// Refresh tokens

func (r *Repo) CreateRefreshToken(ctx context.Context, t *domain.RefreshToken) error {
	return r.q(ctx).Create(t).Error
}

// ConsumeRefreshToken marks the token used; it returns the row even on ErrReused.
func (r *Repo) ConsumeRefreshToken(ctx context.Context, hash string) (*domain.RefreshToken, error) {
	var t domain.RefreshToken
	err := r.q(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("token_hash = ?", hash).First(&t).Error; err != nil {
			return notFound(err)
		}
		res := tx.Model(&domain.RefreshToken{}).Where("token_hash = ? AND used = ?", hash, false).Update("used", true)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return domain.ErrReused
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, domain.ErrReused) {
			return &t, err
		}
		return nil, err
	}
	return &t, nil
}

// RevokeFamily deletes every refresh token descended from one authorization code.
func (r *Repo) RevokeFamily(ctx context.Context, familyID string) error {
	return r.q(ctx).Where("family_id = ?", familyID).Delete(&domain.RefreshToken{}).Error
}

// Signing keys

func (r *Repo) SigningKeys(ctx context.Context) ([]domain.SigningKey, error) {
	var keys []domain.SigningKey
	err := r.q(ctx).Order("created_at ASC").Find(&keys).Error
	return keys, err
}

func (r *Repo) CreateSigningKey(ctx context.Context, k *domain.SigningKey) error {
	return r.q(ctx).Create(k).Error
}

// PurgeExpired removes spent and expired rows.
func (r *Repo) PurgeExpired(ctx context.Context, now time.Time) error {
	return r.q(ctx).Transaction(func(tx *gorm.DB) error {
		for _, m := range []any{&domain.AuthCode{}, &domain.Session{}, &domain.RefreshToken{}, &domain.MCPToken{}} {
			if err := tx.Where("expires_at < ?", now).Delete(m).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
