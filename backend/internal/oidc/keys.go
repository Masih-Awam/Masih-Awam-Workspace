// Package oidc is the framework-free OpenID Provider logic: keys, tokens, and the authorization-code + PKCE flow.
package oidc

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"sync"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/security"
)

// KeyRepo is the persistence the key manager needs.
type KeyRepo interface {
	SigningKeys(ctx context.Context) ([]domain.SigningKey, error)
	CreateSigningKey(ctx context.Context, k *domain.SigningKey) error
}

// Keys signs tokens with the newest active key and verifies against every known key.
type Keys struct {
	mu     sync.RWMutex
	active *rsa.PrivateKey
	kid    string
	public map[string]*rsa.PublicKey
}

// SealKey derives a deterministic 32-byte AES-256 key from the active signing key so sealed
// MCP Bearer tokens persist across server restarts without storing plaintext tokens in SQLite.
func (k *Keys) SealKey() [32]byte {
	return k.deriveSealKey("mawam-mcp-bearer-seal-v1:")
}

// GitHubSealKey derives a deterministic 32-byte AES-256 key for sealing per-user GitHub OAuth tokens.
func (k *Keys) GitHubSealKey() [32]byte {
	return k.deriveSealKey("mawam-github-token-seal-v1:")
}

func (k *Keys) deriveSealKey(domainPrefix string) [32]byte {
	k.mu.RLock()
	active := k.active
	k.mu.RUnlock()
	h := sha256.New()
	_, _ = h.Write([]byte(domainPrefix))
	if active != nil {
		_, _ = h.Write(x509.MarshalPKCS1PrivateKey(active))
	}
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}

// LoadKeys reads the stored keys and creates the first one on a fresh install.
func LoadKeys(ctx context.Context, repo KeyRepo) (*Keys, error) {
	stored, err := repo.SigningKeys(ctx)
	if err != nil {
		return nil, err
	}
	k := &Keys{public: map[string]*rsa.PublicKey{}}
	for _, s := range stored {
		priv, err := parseKey(s.PrivatePEM)
		if err != nil {
			return nil, fmt.Errorf("signing key %s: %w", s.KID, err)
		}
		k.public[s.KID] = &priv.PublicKey
		if s.Active {
			k.active, k.kid = priv, s.KID
		}
	}
	if k.active != nil {
		return k, nil
	}
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return nil, err
	}
	kid := security.NewID()
	rec := &domain.SigningKey{
		KID:        kid,
		PrivatePEM: string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
		Active:     true,
	}
	if err := repo.CreateSigningKey(ctx, rec); err != nil {
		return nil, err
	}
	k.active, k.kid = priv, kid
	k.public[kid] = &priv.PublicKey
	return k, nil
}

func parseKey(p string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(p))
	if block == nil {
		return nil, errors.New("not PEM")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	priv, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("not an RSA key")
	}
	return priv, nil
}

// Sign serializes a compact JWT with the given "typ" header and claim sets merged into one payload.
func (k *Keys) Sign(typ string, claims ...any) (string, error) {
	k.mu.RLock()
	defer k.mu.RUnlock()
	signer, err := jose.NewSigner(
		jose.SigningKey{Algorithm: jose.RS256, Key: jose.JSONWebKey{Key: k.active, KeyID: k.kid}},
		(&jose.SignerOptions{}).WithType(jose.ContentType(typ)),
	)
	if err != nil {
		return "", err
	}
	b := jwt.Signed(signer)
	for _, c := range claims {
		b = b.Claims(c)
	}
	return b.Serialize()
}

// Verify checks the signature (RS256 only) and the "typ" header, then decodes the claims.
// It does not check expiry: callers decide, because logout accepts an expired id_token_hint.
func (k *Keys) Verify(token, typ string, dest ...any) error {
	tok, err := jwt.ParseSigned(token, []jose.SignatureAlgorithm{jose.RS256})
	if err != nil || len(tok.Headers) != 1 {
		return errors.New("malformed token")
	}
	h := tok.Headers[0]
	if got, _ := h.ExtraHeaders[jose.HeaderType].(string); got != typ {
		return errors.New("unexpected token type")
	}
	k.mu.RLock()
	pub := k.public[h.KeyID]
	k.mu.RUnlock()
	if pub == nil {
		return errors.New("unknown signing key")
	}
	return tok.Claims(pub, dest...)
}

// JWKS is the public key set served at jwks_uri.
func (k *Keys) JWKS() jose.JSONWebKeySet {
	k.mu.RLock()
	defer k.mu.RUnlock()
	set := jose.JSONWebKeySet{}
	for kid, pub := range k.public {
		set.Keys = append(set.Keys, jose.JSONWebKey{Key: pub, KeyID: kid, Algorithm: string(jose.RS256), Use: "sig"})
	}
	return set
}
