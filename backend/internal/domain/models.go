// Package domain holds the identity provider's entities and rules.
// It depends only on the standard library; the gorm struct tags are inert metadata.
package domain

import (
	"errors"
	"slices"
	"time"
)

// Scopes the provider understands. Anything else a client asks for is dropped.
const (
	ScopeOpenID        = "openid"
	ScopeProfile       = "profile"
	ScopeEmail         = "email"
	ScopeOfflineAccess = "offline_access"
)

var (
	ErrNotFound           = errors.New("not found")
	ErrReused             = errors.New("single-use credential was already used")
	ErrInvalidCredentials = errors.New("invalid credentials")
)

// SupportedScopes lists every scope the provider will grant.
var SupportedScopes = []string{ScopeOpenID, ScopeProfile, ScopeEmail, ScopeOfflineAccess}

type User struct {
	ID           string `gorm:"primaryKey;size:36"`
	Email        string `gorm:"uniqueIndex;size:255;not null"`
	Name         string `gorm:"size:255;not null"`
	PasswordHash string `gorm:"size:255;not null"`
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Client is a registered relying party. An empty SecretHash marks a public client (PKCE only).
type Client struct {
	ID             string   `gorm:"primaryKey;size:100"`
	Name           string   `gorm:"size:255;not null"`
	SecretHash     string   `gorm:"size:64"`
	RedirectURIs   []string `gorm:"serializer:json;type:text"`
	PostLogoutURIs []string `gorm:"serializer:json;type:text"`
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

func (c *Client) IsPublic() bool { return c.SecretHash == "" }

func (c *Client) HasRedirectURI(uri string) bool { return slices.Contains(c.RedirectURIs, uri) }

func (c *Client) HasPostLogoutURI(uri string) bool { return slices.Contains(c.PostLogoutURIs, uri) }

// AuthCode is a one-time authorization code, stored only as a hash.
type AuthCode struct {
	CodeHash      string `gorm:"primaryKey;size:64"`
	ClientID      string `gorm:"size:100;not null"`
	UserID        string `gorm:"size:36;not null"`
	RedirectURI   string `gorm:"size:2048;not null"`
	CodeChallenge string `gorm:"size:128;not null"`
	Nonce         string `gorm:"size:512"`
	Scope         string `gorm:"size:512;not null"`
	AuthTime      time.Time
	ExpiresAt     time.Time `gorm:"index"`
	Used          bool      `gorm:"not null;default:false"`
}

// Session is a browser login session at the provider, keyed by the hash of its cookie value.
type Session struct {
	IDHash    string `gorm:"primaryKey;size:64"`
	UserID    string `gorm:"size:36;not null"`
	CreatedAt time.Time
	ExpiresAt time.Time `gorm:"index"`
}

// RefreshToken is rotated on every use. FamilyID ties every token descended from one authorization code.
type RefreshToken struct {
	TokenHash string `gorm:"primaryKey;size:64"`
	FamilyID  string `gorm:"index;size:64;not null"`
	ClientID  string `gorm:"size:100;not null"`
	UserID    string `gorm:"size:36;not null"`
	Scope     string `gorm:"size:512;not null"`
	AuthTime  time.Time
	ExpiresAt time.Time `gorm:"index"`
	Used      bool      `gorm:"not null;default:false"`
}

// SigningKey is an RS256 key pair; PrivatePEM is PKCS#8.
type SigningKey struct {
	KID        string `gorm:"primaryKey;size:64"`
	PrivatePEM string `gorm:"type:text;not null"`
	Active     bool   `gorm:"not null;default:true"`
	CreatedAt  time.Time
}

// MCPToken is a revocable, time-limited (24h) Bearer token for authenticating MCP clients.
type MCPToken struct {
	ID              string   `gorm:"primaryKey;size:36"`
	UserID          string   `gorm:"index;size:128;not null"`
	Name            string   `gorm:"type:text;not null;default:''"`
	TokenHash       string   `gorm:"uniqueIndex;size:64;not null"`
	Prefix          string   `gorm:"type:text;not null;default:''"`
	EncryptedToken  string   `gorm:"type:text;not null;default:''"`
	AllowedProjects []string `gorm:"serializer:json;type:text"`
	CreatedAt       time.Time
	ExpiresAt       time.Time  `gorm:"index;not null"`
	RevokedAt       *time.Time `gorm:"index"`
	LastUsedAt      *time.Time
}
