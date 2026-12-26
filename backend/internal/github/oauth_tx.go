package github

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"sync"
	"time"

	"github.com/google/uuid"
)

// HashSessionToken returns a deterministic SHA-256 hex digest of a session cookie value
// for binding OAuth transactions to the active Workspace browser session.
func HashSessionToken(raw string) string {
	if raw == "" {
		return ""
	}
	sum := sha256.Sum256([]byte("mawam-gh-oauth-session:" + raw))
	return hex.EncodeToString(sum[:])
}

// OAuthTxStore holds server-side single-use OAuth PKCE transactions bound to user & session.
type OAuthTxStore struct {
	mu  sync.Mutex
	txs map[string]AuthTransaction
	now func() time.Time
}

// NewOAuthTxStore creates a new in-memory single-use OAuth transaction store.
func NewOAuthTxStore() *OAuthTxStore {
	return &OAuthTxStore{
		txs: make(map[string]AuthTransaction),
		now: func() time.Time { return time.Now().UTC() },
	}
}

// Store records tx under a fresh unpredictable TxID and sweeps expired entries.
func (s *OAuthTxStore) Store(tx AuthTransaction) AuthTransaction {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for k, v := range s.txs {
		if !now.Before(v.ExpiresAt) {
			delete(s.txs, k)
		}
	}
	if tx.TxID == "" {
		tx.TxID = uuid.NewString()
	}
	s.txs[tx.TxID] = tx
	return tx
}

// Consume atomically looks up and deletes txID, verifying state, userID, sessionHash, and expiry.
func (s *OAuthTxStore) Consume(txID, state, userID, sessionHash string) (AuthTransaction, bool) {
	if txID == "" || state == "" || userID == "" || sessionHash == "" {
		return AuthTransaction{}, false
	}
	s.mu.Lock()
	tx, ok := s.txs[txID]
	if ok {
		delete(s.txs, txID)
	}
	s.mu.Unlock()
	if !ok {
		return AuthTransaction{}, false
	}
	if !s.now().Before(tx.ExpiresAt) {
		return AuthTransaction{}, false
	}
	if tx.UserID != userID {
		return AuthTransaction{}, false
	}
	if subtle.ConstantTimeCompare([]byte(tx.SessionHash), []byte(sessionHash)) != 1 {
		return AuthTransaction{}, false
	}
	if subtle.ConstantTimeCompare([]byte(tx.State), []byte(state)) != 1 {
		return AuthTransaction{}, false
	}
	return tx, true
}
