package oidc

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/security"
)

const (
	// MCPTokenTTL defines the 1-day (24h) lifetime for generated MCP Bearer tokens.
	MCPTokenTTL    = 24 * time.Hour
	MCPTokenPrefix = "mawam_mcp_"
)

// ActiveMCPToken represents an unsealed, active MCP Bearer token for display in Workspace Settings.
type ActiveMCPToken struct {
	ID              string     `json:"id"`
	Token           string     `json:"token"`
	AllowedProjects []string   `json:"allowedProjects,omitempty"`
	CreatedAt       time.Time  `json:"createdAt"`
	ExpiresAt       time.Time  `json:"expiresAt"`
	LastUsedAt      *time.Time `json:"lastUsedAt,omitempty"`
}

// MCPCredentialSummary describes an active, non-secret agent MCP credential eligible for project grants.
type MCPCredentialSummary struct {
	CredentialID    string     `json:"credentialId"`
	TokenID         string     `json:"tokenId"`
	Label           string     `json:"label"`
	Scope           string     `json:"scope"` // "project" | "owner_wide"
	AllowedProjects []string   `json:"allowedProjects,omitempty"`
	CreatedAt       time.Time  `json:"createdAt"`
	ExpiresAt       time.Time  `json:"expiresAt"`
	LastUsedAt      *time.Time `json:"lastUsedAt,omitempty"`
}

func sealMCPToken(key [32]byte, plaintext string) (string, error) {
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return "", err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	ct := aead.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.RawURLEncoding.EncodeToString(ct), nil
}

func openMCPToken(key [32]byte, sealed string) (string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(sealed)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return "", err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	ns := aead.NonceSize()
	if len(raw) < ns {
		return "", errors.New("ciphertext too short")
	}
	pt, err := aead.Open(nil, raw[:ns], raw[ns:], nil)
	if err != nil {
		return "", err
	}
	return string(pt), nil
}

// GetActiveMCPToken returns the user's current non-revoked, non-expired MCP Bearer token, if any.
func (s *Service) GetActiveMCPToken(ctx context.Context, userID string) (*ActiveMCPToken, error) {
	now := s.opt.Now()
	row, err := s.repo.ActiveMCPTokenByUser(ctx, userID, now)
	if err != nil {
		return nil, err
	}
	if row.RevokedAt != nil || !now.Before(row.ExpiresAt) {
		return nil, domain.ErrNotFound
	}
	token, err := openMCPToken(s.keys.SealKey(), row.EncryptedToken)
	if err != nil {
		return nil, domain.ErrNotFound
	}
	return &ActiveMCPToken{
		ID:              row.ID,
		Token:           token,
		AllowedProjects: row.AllowedProjects,
		CreatedAt:       row.CreatedAt,
		ExpiresAt:       row.ExpiresAt,
		LastUsedAt:      row.LastUsedAt,
	}, nil
}

// ListProjectMCPCredentials returns non-secret metadata for active MCP credentials owned by userID that can access projectID.
func (s *Service) ListProjectMCPCredentials(ctx context.Context, userID, projectID string) ([]MCPCredentialSummary, error) {
	now := s.opt.Now()
	rows, err := s.repo.ListActiveMCPTokensByUser(ctx, userID, now)
	if err != nil {
		return nil, err
	}
	out := make([]MCPCredentialSummary, 0, len(rows))
	for _, row := range rows {
		if row.RevokedAt != nil || !now.Before(row.ExpiresAt) {
			continue
		}
		scope := "owner_wide"
		if len(row.AllowedProjects) > 0 {
			if !slices.Contains(row.AllowedProjects, projectID) {
				continue
			}
			scope = "project"
		}
		shortID := row.ID
		if len(shortID) > 8 {
			shortID = shortID[:8]
		}
		out = append(out, MCPCredentialSummary{
			CredentialID:    "mcp:" + row.ID,
			TokenID:         row.ID,
			Label:           "MCP Token " + shortID + " (" + scope + ")",
			Scope:           scope,
			AllowedProjects: row.AllowedProjects,
			CreatedAt:       row.CreatedAt,
			ExpiresAt:       row.ExpiresAt,
			LastUsedAt:      row.LastUsedAt,
		})
	}
	return out, nil
}

// CreateScopedMCPToken mints a new 24h MCP Bearer token restricted to allowedProjects (or owner-wide if empty).
func (s *Service) CreateScopedMCPToken(ctx context.Context, userID string, allowedProjects []string) (*ActiveMCPToken, error) {
	if strings.TrimSpace(userID) == "" {
		return nil, errors.New("user id is required")
	}
	var cleanAllowed []string
	for _, pid := range allowedProjects {
		trimmed := strings.TrimSpace(pid)
		if !domain.ValidProjectID(trimmed) {
			return nil, domain.ErrInvalidProject
		}
		cleanAllowed = append(cleanAllowed, trimmed)
	}
	rnd := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, rnd); err != nil {
		return nil, err
	}
	rawToken := MCPTokenPrefix + base64.RawURLEncoding.EncodeToString(rnd)
	sealed, err := sealMCPToken(s.keys.SealKey(), rawToken)
	if err != nil {
		return nil, err
	}
	now := s.opt.Now()
	row := &domain.MCPToken{
		ID:              uuid.NewString(),
		UserID:          userID,
		TokenHash:       security.HashToken(rawToken),
		EncryptedToken:  sealed,
		AllowedProjects: cleanAllowed,
		CreatedAt:       now,
		ExpiresAt:       now.Add(MCPTokenTTL),
	}
	if err := s.repo.CreateMCPToken(ctx, row); err != nil {
		return nil, err
	}
	return &ActiveMCPToken{
		ID:              row.ID,
		Token:           rawToken,
		AllowedProjects: cleanAllowed,
		CreatedAt:       row.CreatedAt,
		ExpiresAt:       row.ExpiresAt,
	}, nil
}

// EnsureActiveMCPToken returns the user's existing active 24h Bearer token, or mints a new one if none exists.
func (s *Service) EnsureActiveMCPToken(ctx context.Context, userID string) (*ActiveMCPToken, error) {
	if existing, err := s.GetActiveMCPToken(ctx, userID); err == nil {
		return existing, nil
	}
	if strings.TrimSpace(userID) == "" {
		return nil, errors.New("user id is required")
	}
	rnd := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, rnd); err != nil {
		return nil, err
	}
	rawToken := MCPTokenPrefix + base64.RawURLEncoding.EncodeToString(rnd)
	sealed, err := sealMCPToken(s.keys.SealKey(), rawToken)
	if err != nil {
		return nil, err
	}
	now := s.opt.Now()
	row := &domain.MCPToken{
		ID:             uuid.NewString(),
		UserID:         userID,
		TokenHash:      security.HashToken(rawToken),
		EncryptedToken: sealed,
		CreatedAt:      now,
		ExpiresAt:      now.Add(MCPTokenTTL),
	}
	if err := s.repo.CreateMCPToken(ctx, row); err != nil {
		return nil, err
	}
	return &ActiveMCPToken{
		ID:        row.ID,
		Token:     rawToken,
		CreatedAt: row.CreatedAt,
		ExpiresAt: row.ExpiresAt,
	}, nil
}

// RevokeMCPTokens revokes all active MCP Bearer tokens for the given user.
func (s *Service) RevokeMCPTokens(ctx context.Context, userID string) error {
	_, err := s.repo.RevokeUserMCPTokens(ctx, userID, s.opt.Now())
	return err
}

// AuthenticateMCPToken verifies a raw MCP Bearer token and updates its last-used timestamp.
func (s *Service) AuthenticateMCPToken(ctx context.Context, rawToken string) (*domain.MCPToken, error) {
	trimmed := strings.TrimSpace(rawToken)
	if !strings.HasPrefix(trimmed, MCPTokenPrefix) {
		return nil, domain.ErrInvalidCredentials
	}
	tok, err := s.repo.MCPTokenByHash(ctx, security.HashToken(trimmed))
	if err != nil {
		return nil, domain.ErrInvalidCredentials
	}
	now := s.opt.Now()
	if tok.RevokedAt != nil || !now.Before(tok.ExpiresAt) {
		return nil, domain.ErrInvalidCredentials
	}
	_ = s.repo.TouchMCPTokenLastUsed(ctx, tok.ID, now)
	return tok, nil
}

// IsMCPTokenActive reports whether tokenID belongs to userID and is neither revoked nor expired.
func (s *Service) IsMCPTokenActive(ctx context.Context, userID, tokenID string) bool {
	uid := strings.TrimSpace(userID)
	tid := strings.TrimSpace(tokenID)
	if uid == "" || tid == "" {
		return false
	}
	toks, err := s.repo.ListActiveMCPTokensByUser(ctx, uid, s.opt.Now())
	if err != nil {
		return false
	}
	for _, t := range toks {
		if t.ID == tid {
			return true
		}
	}
	return false
}
