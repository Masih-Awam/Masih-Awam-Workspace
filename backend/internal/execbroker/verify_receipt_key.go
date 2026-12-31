package execbroker

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// receiptKnownKeys records server-side receipt signing keys loaded by VerifyService instances
// so legacy package-level validation helpers can verify HMAC-bound receipts without exposing keys.
var (
	receiptKnownKeysMu sync.RWMutex
	receiptKnownKeys   = map[string][]byte{}
)

// ensureReceiptKey loads (or initializes once) the persistent HMAC key used to authenticate
// verification receipts. Missing key material is created atomically with 0600 permissions;
// unreadable or malformed key files fail closed.
func (s *VerifyService) ensureReceiptKey() ([]byte, error) {
	s.receiptKeyMu.Lock()
	defer s.receiptKeyMu.Unlock()
	if len(s.receiptKey) == 32 {
		return s.receiptKey, nil
	}
	if s.receiptKeyErr != nil {
		return nil, s.receiptKeyErr
	}
	if strings.TrimSpace(s.execRoot) == "" {
		s.receiptKeyErr = errors.New("verification receipt key root is not configured")
		return nil, s.receiptKeyErr
	}
	keyPath := filepath.Join(s.execRoot, "verify", "receipt.key")
	raw, err := os.ReadFile(keyPath)
	if errors.Is(err, os.ErrNotExist) {
		raw = make([]byte, 32)
		if _, rErr := rand.Read(raw); rErr != nil {
			s.receiptKeyErr = fmt.Errorf("generate verification receipt key: %w", rErr)
			return nil, s.receiptKeyErr
		}
		if err := os.MkdirAll(filepath.Dir(keyPath), 0o750); err != nil {
			s.receiptKeyErr = err
			return nil, err
		}
		tmp := keyPath + ".tmp"
		if err := writeSyncedFile(tmp, raw, 0o600); err != nil {
			s.receiptKeyErr = err
			return nil, err
		}
		if err := os.Rename(tmp, keyPath); err != nil {
			_ = os.Remove(tmp)
			s.receiptKeyErr = err
			return nil, err
		}
	} else if err != nil {
		s.receiptKeyErr = fmt.Errorf("read verification receipt key: %w", err)
		return nil, s.receiptKeyErr
	}
	if len(raw) != 32 {
		s.receiptKeyErr = errors.New("verification receipt key is invalid")
		return nil, s.receiptKeyErr
	}
	s.receiptKey = append([]byte(nil), raw...)
	receiptKnownKeysMu.Lock()
	receiptKnownKeys[string(raw)] = append([]byte(nil), raw...)
	receiptKnownKeysMu.Unlock()
	return s.receiptKey, nil
}

// loadExistingReceiptKey loads key material persisted by an earlier verification run without
// creating a new key. Read-only listing/validation must never mint a key that would invalidate
// historical receipts.
func (s *VerifyService) loadExistingReceiptKey() ([]byte, error) {
	s.receiptKeyMu.Lock()
	defer s.receiptKeyMu.Unlock()
	if len(s.receiptKey) == 32 {
		return s.receiptKey, nil
	}
	if s.receiptKeyErr != nil {
		return nil, s.receiptKeyErr
	}
	if strings.TrimSpace(s.execRoot) == "" {
		return nil, errors.New("verification receipt key root is not configured")
	}
	raw, err := os.ReadFile(filepath.Join(s.execRoot, "verify", "receipt.key"))
	if err != nil {
		return nil, err
	}
	if len(raw) != 32 {
		return nil, errors.New("verification receipt key is invalid")
	}
	s.receiptKey = append([]byte(nil), raw...)
	receiptKnownKeysMu.Lock()
	receiptKnownKeys[string(raw)] = append([]byte(nil), raw...)
	receiptKnownKeysMu.Unlock()
	return s.receiptKey, nil
}

func (s *VerifyService) receiptTrust(r SourceVerificationReceipt) bool {
	if !r.PublishReady {
		return false
	}
	key, err := s.loadExistingReceiptKey()
	if err != nil {
		return false
	}
	return validateReceiptForPromotionWithKey(r.ProjectID, r, key) == nil
}

func receiptDigestWithKey(rec SourceVerificationReceipt, key []byte) string {
	copyRec := rec
	copyRec.ReceiptDigest = ""
	copyRec.Stale = false
	raw, _ := json.Marshal(copyRec)
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(raw)
	return hex.EncodeToString(mac.Sum(nil))
}

// computeReceiptDigest signs the receipt with this service's persistent HMAC key.
func (s *VerifyService) computeReceiptDigest(rec SourceVerificationReceipt) (string, error) {
	key, err := s.ensureReceiptKey()
	if err != nil {
		return "", err
	}
	return receiptDigestWithKey(rec, key), nil
}

func (s *VerifyService) validateReceiptForPromotion(projectID string, rec SourceVerificationReceipt) error {
	key, err := s.loadExistingReceiptKey()
	if err != nil {
		return ErrReceiptUntrusted
	}
	return validateReceiptForPromotionWithKey(projectID, rec, key)
}
