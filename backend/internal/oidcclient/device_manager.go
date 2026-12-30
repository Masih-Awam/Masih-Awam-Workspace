package oidcclient

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"
)

const (
	// DeviceMaxActiveTransactions bounds the in-memory transaction store.
	DeviceMaxActiveTransactions = 256
	// DeviceMaxTransactionTTL keeps server-side pairing state short lived.
	DeviceMaxTransactionTTL = 10 * time.Minute
	// DeviceMaxTransactionTTLSeconds is the same bound in seconds for cookie Max-Age.
	DeviceMaxTransactionTTLSeconds = 600
	maxTransientFailures           = 3
	maxBackoff                     = 60 * time.Second
	minRetryDelay                  = time.Second
)

var (
	ErrDeviceFlowBusy = errors.New("too many pending device sign-in transactions")
	ErrDeviceBinding  = errors.New("device sign-in binding does not match")
)

// StartOptions binds a new pairing transaction to the optional desktop
// instance/generation that requested it.
type StartOptions struct {
	ReturnTo          string
	DesktopInstanceID string
	DesktopGeneration string
	Desktop           bool
}

// StartedDevicePairing is the server-side start result. BindingSecret is
// placed only in an HttpOnly sealed cookie and never in JSON responses.
type StartedDevicePairing struct {
	TransactionID           string
	BindingSecret           string
	UserCode                string
	VerificationURI         string
	VerificationURIComplete string
	ExpiresAt               time.Time
	Interval                time.Duration
	ReturnTo                string
	Desktop                 bool
}

// DeviceBinding identifies the calling desktop instance, when applicable.
type DeviceBinding struct {
	InstanceID string
	Generation string
}

// DevicePairingResult is the demand-driven status of one pairing transaction.
type DevicePairingResult struct {
	Status     string // pending, complete, denied, expired, error
	ErrorCode  string
	RetryAfter time.Duration
	Session    *AuthSession
	Matched    bool
	Desktop    bool
	ReturnTo   string
}

type deviceTransaction struct {
	id                   string
	bindingHash          []byte
	returnTo             string
	desktop              bool
	instanceID           string
	instanceGeneration   string
	deviceCode           string
	userCode             string
	verificationURI      string
	verificationComplete string
	expiresAt            time.Time
	interval             time.Duration
	nextPollAt           time.Time
	inFlight             bool
	transientFailures    int
}

// DeviceManager owns the bounded, ephemeral, demand-driven device flow state
// machine shared by browser and desktop Workspace deployments.
type DeviceManager struct {
	client    *Client
	mu        sync.Mutex
	txs       map[string]*deviceTransaction
	maxActive int
	now       func() time.Time
}

// NewDeviceManager creates an empty bounded transaction manager.
func NewDeviceManager(client *Client) *DeviceManager {
	return &DeviceManager{
		client:    client,
		txs:       make(map[string]*deviceTransaction),
		maxActive: DeviceMaxActiveTransactions,
		now:       func() time.Time { return time.Now().UTC() },
	}
}

func randomHex(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func randomSecret() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func hashBinding(secret string) []byte {
	sum := sha256.Sum256([]byte(secret))
	return sum[:]
}

func bindingMatches(tx *deviceTransaction, secret string) bool {
	if tx == nil || secret == "" || len(tx.bindingHash) != sha256.Size {
		return false
	}
	candidate := hashBinding(secret)
	return subtle.ConstantTimeCompare(candidate, tx.bindingHash) == 1
}

func (m *DeviceManager) nowUTC() time.Time {
	if m.now != nil {
		return m.now().UTC()
	}
	return time.Now().UTC()
}

func (m *DeviceManager) cleanupLocked(now time.Time) {
	for id, tx := range m.txs {
		if !now.Before(tx.expiresAt) {
			tx.deviceCode = ""
			delete(m.txs, id)
		}
	}
}

// Start requests a new device authorization from the provider and stores a
// bound, short-lived transaction. No polling goroutine is created.
func (m *DeviceManager) Start(ctx context.Context, opts StartOptions) (StartedDevicePairing, error) {
	if m == nil || m.client == nil {
		return StartedDevicePairing{}, ErrOIDCUnavailable
	}
	now := m.nowUTC()
	m.mu.Lock()
	m.cleanupLocked(now)
	if len(m.txs) >= m.maxActive {
		m.mu.Unlock()
		return StartedDevicePairing{}, ErrDeviceFlowBusy
	}
	m.mu.Unlock()

	auth, err := m.client.StartDeviceAuthorization(ctx)
	if err != nil {
		return StartedDevicePairing{}, err
	}
	txID, err := randomHex(32)
	if err != nil {
		return StartedDevicePairing{}, ErrOIDCUnavailable
	}
	bindingSecret, err := randomSecret()
	if err != nil {
		return StartedDevicePairing{}, ErrOIDCUnavailable
	}
	now = m.nowUTC()
	expiresAt := now.Add(time.Duration(auth.ExpiresIn) * time.Second)
	if maxExpiry := now.Add(DeviceMaxTransactionTTL); expiresAt.After(maxExpiry) {
		expiresAt = maxExpiry
	}
	interval := time.Duration(auth.Interval) * time.Second
	if interval < minRetryDelay {
		interval = defaultPollInterval
	}
	if interval > maxPollInterval {
		interval = maxPollInterval
	}
	tx := &deviceTransaction{
		id:                   txID,
		bindingHash:          hashBinding(bindingSecret),
		returnTo:             SafeReturnTo(opts.ReturnTo),
		desktop:              opts.Desktop,
		instanceID:           strings.TrimSpace(opts.DesktopInstanceID),
		instanceGeneration:   strings.TrimSpace(opts.DesktopGeneration),
		deviceCode:           auth.DeviceCode,
		userCode:             auth.UserCode,
		verificationURI:      auth.VerificationURI,
		verificationComplete: auth.VerificationURIComplete,
		expiresAt:            expiresAt,
		interval:             interval,
		nextPollAt:           now.Add(interval),
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now = m.nowUTC()
	m.cleanupLocked(now)
	if len(m.txs) >= m.maxActive {
		return StartedDevicePairing{}, ErrDeviceFlowBusy
	}
	m.txs[tx.id] = tx
	return StartedDevicePairing{
		TransactionID:           tx.id,
		BindingSecret:           bindingSecret,
		UserCode:                tx.userCode,
		VerificationURI:         tx.verificationURI,
		VerificationURIComplete: tx.verificationComplete,
		ExpiresAt:               tx.expiresAt,
		Interval:                tx.interval,
		ReturnTo:                tx.returnTo,
		Desktop:                 tx.desktop,
	}, nil
}

func (m *DeviceManager) checkBindingLocked(tx *deviceTransaction, secret string, desktop DeviceBinding) (matched, allowed bool) {
	if tx == nil {
		return false, true
	}
	if !bindingMatches(tx, secret) {
		return true, false
	}
	if tx.desktop {
		if tx.instanceID == "" || tx.instanceGeneration == "" ||
			desktop.InstanceID != tx.instanceID || desktop.Generation != tx.instanceGeneration {
			return true, false
		}
	}
	return true, true
}

// Status is demand-driven: only an allowed, due status request performs one
// upstream poll. Concurrent/in-flight or too-early calls do not amplify polls.
func (m *DeviceManager) Status(ctx context.Context, txID, bindingSecret string, desktop DeviceBinding) DevicePairingResult {
	if m == nil || m.client == nil {
		return DevicePairingResult{Status: "error", ErrorCode: "provider_unavailable", Matched: true}
	}
	now := m.nowUTC()
	m.mu.Lock()
	m.cleanupLocked(now)
	tx, exists := m.txs[txID]
	if exists {
		_, allowed := m.checkBindingLocked(tx, bindingSecret, desktop)
		if !allowed {
			m.mu.Unlock()
			return DevicePairingResult{Status: "error", ErrorCode: "pairing_binding_invalid", Matched: false}
		}
	}
	if !exists {
		m.mu.Unlock()
		return DevicePairingResult{Status: "expired", Matched: true}
	}
	if tx.inFlight {
		m.mu.Unlock()
		return DevicePairingResult{Status: "pending", RetryAfter: tx.interval, Matched: true}
	}
	if now.Before(tx.nextPollAt) {
		wait := tx.nextPollAt.Sub(now)
		if wait < minRetryDelay {
			wait = minRetryDelay
		}
		m.mu.Unlock()
		return DevicePairingResult{Status: "pending", RetryAfter: wait, Matched: true}
	}
	tx.inFlight = true
	deviceCode := tx.deviceCode
	m.mu.Unlock()

	result := m.client.PollDeviceToken(ctx, deviceCode)

	now = m.nowUTC()
	m.mu.Lock()
	defer m.mu.Unlock()
	current, stillExists := m.txs[txID]
	if !stillExists || current != tx {
		// Cancelled, expired, logged out or shut down while the upstream
		// request was in flight. The session must never be issued now.
		if result.Session != nil {
			result.Session = nil
		}
		return DevicePairingResult{Status: "expired", Matched: true}
	}
	tx.inFlight = false
	if !now.Before(tx.expiresAt) {
		tx.deviceCode = ""
		delete(m.txs, txID)
		return DevicePairingResult{Status: "expired", Matched: true}
	}
	switch result.Status {
	case DevicePollPending:
		tx.transientFailures = 0
		tx.nextPollAt = now.Add(tx.interval)
		return DevicePairingResult{Status: "pending", RetryAfter: tx.interval, Matched: true}
	case DevicePollSlowDown:
		tx.transientFailures = 0
		tx.interval += 5 * time.Second
		if tx.interval > maxPollInterval {
			tx.interval = maxPollInterval
		}
		tx.nextPollAt = now.Add(tx.interval)
		return DevicePairingResult{Status: "pending", RetryAfter: tx.interval, Matched: true}
	case DevicePollComplete:
		session := result.Session
		tx.deviceCode = ""
		delete(m.txs, txID)
		if session == nil {
			return DevicePairingResult{Status: "error", ErrorCode: "identity_verification_failed", Matched: true}
		}
		return DevicePairingResult{Status: "complete", Session: session, Matched: true, Desktop: tx.desktop, ReturnTo: tx.returnTo}
	case DevicePollDenied:
		tx.deviceCode = ""
		delete(m.txs, txID)
		return DevicePairingResult{Status: "denied", ErrorCode: "access_denied", Matched: true}
	case DevicePollExpired:
		tx.deviceCode = ""
		delete(m.txs, txID)
		return DevicePairingResult{Status: "expired", Matched: true}
	case DevicePollTransient:
		tx.transientFailures++
		if tx.transientFailures >= maxTransientFailures {
			tx.deviceCode = ""
			delete(m.txs, txID)
			return DevicePairingResult{Status: "error", ErrorCode: "provider_unavailable", Matched: true}
		}
		backoff := tx.interval
		for i := 1; i < tx.transientFailures; i++ {
			backoff *= 2
			if backoff >= maxBackoff {
				backoff = maxBackoff
				break
			}
		}
		if result.RetryAfter > backoff {
			backoff = result.RetryAfter
		}
		if backoff > maxBackoff {
			backoff = maxBackoff
		}
		tx.nextPollAt = now.Add(backoff)
		return DevicePairingResult{Status: "pending", RetryAfter: backoff, Matched: true}
	default:
		code := sanitizeErrorCode(result.ErrorCode)
		tx.deviceCode = ""
		delete(m.txs, txID)
		return DevicePairingResult{Status: "error", ErrorCode: code, Matched: true}
	}
}

// Cancel deletes a matching pending transaction immediately. A wrong binding
// cannot cancel another browser's transaction.
func (m *DeviceManager) Cancel(txID, bindingSecret string, desktop DeviceBinding) (matched, cancelled bool) {
	if m == nil {
		return false, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanupLocked(m.nowUTC())
	tx, ok := m.txs[txID]
	if !ok {
		return false, false
	}
	matched, allowed := m.checkBindingLocked(tx, bindingSecret, desktop)
	if !allowed {
		return true, false
	}
	tx.deviceCode = ""
	delete(m.txs, txID)
	return true, true
}

// CancelBinding cancels a transaction using only its browser binding secret.
// It is used during logout after the browser proves it owns the binding cookie.
func (m *DeviceManager) CancelBinding(txID, bindingSecret string) bool {
	if m == nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	tx, ok := m.txs[txID]
	if !ok || !bindingMatches(tx, bindingSecret) {
		return false
	}
	tx.deviceCode = ""
	delete(m.txs, txID)
	return true
}

// CancelInstance cancels every pending transaction for a desktop instance.
func (m *DeviceManager) CancelInstance(instanceID string) {
	if m == nil || instanceID == "" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, tx := range m.txs {
		if tx.desktop && tx.instanceID == instanceID {
			tx.deviceCode = ""
			delete(m.txs, id)
		}
	}
}

// Shutdown clears all pending secrets and prevents late completion.
func (m *DeviceManager) Shutdown() {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, tx := range m.txs {
		tx.deviceCode = ""
		delete(m.txs, id)
	}
}

// ActiveCount returns the number of live pending transactions after cleanup.
func (m *DeviceManager) ActiveCount() int {
	if m == nil {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanupLocked(m.nowUTC())
	return len(m.txs)
}
