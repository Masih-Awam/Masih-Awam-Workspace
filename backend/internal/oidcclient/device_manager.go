package oidcclient

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"
)

const (
	// DeviceMaxActiveTransactions bounds the in-memory transaction store,
	// including in-progress starts that have not returned from the provider.
	DeviceMaxActiveTransactions = 256
	// DeviceMaxTransactionTTL keeps server-side pairing state short lived.
	DeviceMaxTransactionTTL = 10 * time.Minute
	// DeviceMaxTransactionTTLSeconds is the same bound in seconds for cookie Max-Age.
	DeviceMaxTransactionTTLSeconds = 600
	maxTransientFailures           = 3
	minRetryDelay                  = time.Second
	deviceStartTimeout             = 30 * time.Second
	devicePollTimeout              = 45 * time.Second
	defaultMaxBrowserSessions      = 4096
)

var (
	ErrDeviceFlowBusy        = errors.New("too many pending device sign-in transactions")
	ErrDeviceStartInProgress = errors.New("device sign-in start already in progress for this browser")
	ErrDeviceStartCanceled   = errors.New("device sign-in start was canceled")
	ErrDeviceManagerClosed   = errors.New("device sign-in manager is shut down")
	ErrDeviceBinding         = errors.New("device sign-in binding does not match")
)

// StartOptions binds a new pairing transaction to the browser session cookie
// and, for desktop, the initiating instance/generation.
type StartOptions struct {
	BrowserID         string
	ReturnTo          string
	DesktopInstanceID string
	DesktopGeneration string
	Desktop           bool
}

// StartedDevicePairing is the server-side start result. BindingSecret matches
// the stable sealed browser credential and is never returned in JSON.
type StartedDevicePairing struct {
	TransactionID           string
	BindingSecret           string
	BrowserID               string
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
// A completed result is two-phase: Status marks the transaction complete and
// TakeCompleted atomically consumes the session once under the caller's short
// finalization critical section. Session is intentionally never set by Status.
type DevicePairingResult struct {
	Status     string // pending, complete, denied, expired, error
	ErrorCode  string
	RetryAfter time.Duration
	Session    *AuthSession
	Matched    bool
	Desktop    bool
	ReturnTo   string
}

type startReservation struct {
	token  string
	cancel context.CancelFunc
}

type browserSessionRecord struct {
	browserID string
	expiresAt time.Time
}

type deviceTransaction struct {
	id                   string
	bindingHash          []byte
	browserID            string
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
	pollCancel           context.CancelFunc
	transientFailures    int
	completed            *AuthSession
}

// DeviceManager owns the bounded, ephemeral, demand-driven device flow state
// machine shared by browser and desktop Workspace deployments.
type DeviceManager struct {
	client             *Client
	mu                 sync.Mutex
	txs                map[string]*deviceTransaction
	browserTx          map[string]string
	reservations       map[string]*startReservation
	browserSessions    map[string]browserSessionRecord
	maxActive          int
	maxBrowserSessions int
	closed             bool
	now                func() time.Time
}

// NewDeviceManager creates an empty bounded transaction manager.
func NewDeviceManager(client *Client) *DeviceManager {
	return &DeviceManager{
		client:             client,
		txs:                make(map[string]*deviceTransaction),
		browserTx:          make(map[string]string),
		reservations:       make(map[string]*startReservation),
		browserSessions:    make(map[string]browserSessionRecord),
		maxActive:          DeviceMaxActiveTransactions,
		maxBrowserSessions: defaultMaxBrowserSessions,
		now:                func() time.Time { return time.Now().UTC() },
	}
}

func randomHex(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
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

func (m *DeviceManager) removeTxLocked(id string) {
	tx, ok := m.txs[id]
	if !ok {
		return
	}
	if tx.pollCancel != nil {
		tx.pollCancel()
		tx.pollCancel = nil
	}
	tx.deviceCode = ""
	tx.completed = nil
	if tx.browserID != "" && m.browserTx[tx.browserID] == id {
		delete(m.browserTx, tx.browserID)
	}
	delete(m.txs, id)
}

func (m *DeviceManager) cleanupLocked(now time.Time) {
	for id, tx := range m.txs {
		if !now.Before(tx.expiresAt) {
			m.removeTxLocked(id)
		}
	}
}

func (m *DeviceManager) activeSlotsLocked() int {
	return len(m.txs) + len(m.reservations)
}

func safeDelay(delay time.Duration) time.Duration {
	if delay < minRetryDelay {
		delay = minRetryDelay
	}
	if delay > maxSafeDelay {
		return maxSafeDelay
	}
	return delay
}

func safeAddDuration(a, b time.Duration) time.Duration {
	if a >= maxSafeDelay || b >= maxSafeDelay-a {
		return maxSafeDelay
	}
	return a + b
}

func exponentialBackoff(interval time.Duration, failures int, retryAfter time.Duration) time.Duration {
	delay := safeDelay(interval)
	for i := 1; i < failures; i++ {
		if delay >= maxSafeDelay/2 {
			delay = maxSafeDelay
			break
		}
		delay *= 2
	}
	if retryAfter > delay {
		delay = retryAfter
	}
	return safeDelay(delay)
}

// Start requests a new device authorization from the provider and stores a
// bound, short-lived transaction. It reserves the browser's single start slot
// and replaces any previous transaction for that browser before provider I/O,
// without holding any lock across the network call. No polling goroutine is
// created.
func (m *DeviceManager) Start(ctx context.Context, opts StartOptions) (StartedDevicePairing, error) {
	if m == nil || m.client == nil {
		return StartedDevicePairing{}, ErrOIDCUnavailable
	}
	browserID := strings.TrimSpace(opts.BrowserID)
	if browserID == "" {
		generated, err := randomHex(16)
		if err != nil {
			return StartedDevicePairing{}, ErrOIDCUnavailable
		}
		browserID = generated
	}
	reservationToken, err := randomHex(16)
	if err != nil {
		return StartedDevicePairing{}, ErrOIDCUnavailable
	}

	now := m.nowUTC()
	m.mu.Lock()
	m.cleanupLocked(now)
	if m.closed {
		m.mu.Unlock()
		return StartedDevicePairing{}, ErrDeviceManagerClosed
	}
	if _, exists := m.reservations[browserID]; exists {
		m.mu.Unlock()
		return StartedDevicePairing{}, ErrDeviceStartInProgress
	}
	if previousID, ok := m.browserTx[browserID]; ok {
		m.removeTxLocked(previousID)
	}
	if m.activeSlotsLocked() >= m.maxActive {
		m.mu.Unlock()
		return StartedDevicePairing{}, ErrDeviceFlowBusy
	}
	startCtx, cancelStart := context.WithTimeout(ctx, deviceStartTimeout)
	m.reservations[browserID] = &startReservation{token: reservationToken, cancel: cancelStart}
	m.mu.Unlock()

	auth, startErr := m.client.StartDeviceAuthorization(startCtx)
	cancelStart()

	if startErr != nil {
		m.mu.Lock()
		res := m.reservations[browserID]
		canceled := res == nil || res.token != reservationToken
		if res != nil && res.token == reservationToken {
			delete(m.reservations, browserID)
		}
		closed := m.closed
		m.mu.Unlock()
		if closed {
			return StartedDevicePairing{}, ErrDeviceManagerClosed
		}
		if canceled || errors.Is(startErr, context.Canceled) {
			return StartedDevicePairing{}, ErrDeviceStartCanceled
		}
		return StartedDevicePairing{}, startErr
	}

	txID, err := randomHex(32)
	if err != nil {
		m.releaseReservation(browserID, reservationToken)
		return StartedDevicePairing{}, ErrOIDCUnavailable
	}
	// The stable sealed browser credential is the transaction binding proof;
	// there is no mutable per-transaction binding cookie to race on delivery.
	bindingSecret := browserID

	now = m.nowUTC()
	expiresAt := now.Add(time.Duration(auth.ExpiresIn) * time.Second)
	if maxExpiry := now.Add(DeviceMaxTransactionTTL); expiresAt.After(maxExpiry) {
		expiresAt = maxExpiry
	}
	interval := time.Duration(auth.Interval) * time.Second
	if interval < minRetryDelay {
		interval = defaultPollInterval
	}
	interval = safeDelay(interval)
	tx := &deviceTransaction{
		id:                   txID,
		bindingHash:          hashBinding(bindingSecret),
		browserID:            browserID,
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
	res := m.reservations[browserID]
	if m.closed {
		if res != nil && res.token == reservationToken {
			delete(m.reservations, browserID)
		}
		return StartedDevicePairing{}, ErrDeviceManagerClosed
	}
	if res == nil || res.token != reservationToken {
		return StartedDevicePairing{}, ErrDeviceStartCanceled
	}
	delete(m.reservations, browserID)
	if m.activeSlotsLocked() >= m.maxActive {
		return StartedDevicePairing{}, ErrDeviceFlowBusy
	}
	m.txs[tx.id] = tx
	m.browserTx[browserID] = tx.id
	return StartedDevicePairing{
		TransactionID:           tx.id,
		BindingSecret:           bindingSecret,
		BrowserID:               browserID,
		UserCode:                tx.userCode,
		VerificationURI:         tx.verificationURI,
		VerificationURIComplete: tx.verificationComplete,
		ExpiresAt:               tx.expiresAt,
		Interval:                tx.interval,
		ReturnTo:                tx.returnTo,
		Desktop:                 tx.desktop,
	}, nil
}

func (m *DeviceManager) releaseReservation(browserID, token string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	res := m.reservations[browserID]
	if res != nil && res.token == token {
		delete(m.reservations, browserID)
	}
}

// IsActive reports whether the exact transaction/binding is still live and not
// canceled, completed, replaced, expired or shut down.
func (m *DeviceManager) IsActive(txID, bindingSecret string) bool {
	if m == nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanupLocked(m.nowUTC())
	tx, ok := m.txs[txID]
	return ok && bindingMatches(tx, bindingSecret)
}

// IsBrowserIdle reports whether no transaction or start reservation is active
// for browserID.
func (m *DeviceManager) IsBrowserIdle(browserID string) bool {
	if m == nil || browserID == "" {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanupLocked(m.nowUTC())
	if _, reserved := m.reservations[browserID]; reserved {
		return false
	}
	_, active := m.browserTx[browserID]
	return !active
}

func (m *DeviceManager) cleanupBrowserSessionsLocked(now time.Time) {
	for id, rec := range m.browserSessions {
		if !now.Before(rec.expiresAt) {
			delete(m.browserSessions, id)
		}
	}
}

func (m *DeviceManager) browserSessionLimit() int {
	if m.maxBrowserSessions > 0 {
		return m.maxBrowserSessions
	}
	return defaultMaxBrowserSessions
}

// RegisterBrowserSession adds a positive live-session record. Missing, expired
// or evicted records fail closed; eviction invalidates the oldest session
// rather than ever authorizing an absent record.
func (m *DeviceManager) RegisterBrowserSession(browserID, sessionID string, expiresAt time.Time) bool {
	if m == nil || browserID == "" || sessionID == "" {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return false
	}
	now := m.nowUTC()
	if !expiresAt.After(now) {
		return false
	}
	if m.browserSessions == nil {
		m.browserSessions = make(map[string]browserSessionRecord)
	}
	m.cleanupBrowserSessionsLocked(now)
	if _, exists := m.browserSessions[sessionID]; exists {
		return false
	}
	limit := m.browserSessionLimit()
	for len(m.browserSessions) >= limit {
		var oldestID string
		var oldest time.Time
		for id, candidate := range m.browserSessions {
			if oldestID == "" || candidate.expiresAt.Before(oldest) {
				oldestID, oldest = id, candidate.expiresAt
			}
		}
		if oldestID == "" {
			break
		}
		delete(m.browserSessions, oldestID)
	}
	m.browserSessions[sessionID] = browserSessionRecord{browserID: browserID, expiresAt: expiresAt}
	return true
}

// ValidateBrowserSession requires a positive, live, non-expired record for the
// exact BrowserID + SessionID pair.
func (m *DeviceManager) ValidateBrowserSession(browserID, sessionID string) bool {
	if m == nil || browserID == "" || sessionID == "" {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.browserSessions == nil {
		return false
	}
	now := m.nowUTC()
	m.cleanupBrowserSessionsLocked(now)
	rec, ok := m.browserSessions[sessionID]
	if !ok {
		return false
	}
	return rec.browserID == browserID && now.Before(rec.expiresAt)
}

// RevokeBrowserSessions removes every positive live-session record for one
// established browser credential. Missing records therefore stay invalid.
func (m *DeviceManager) RevokeBrowserSessions(browserID string) {
	if m == nil || browserID == "" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, rec := range m.browserSessions {
		if rec.browserID == browserID {
			delete(m.browserSessions, id)
		}
	}
}

// RevokeBrowserSession removes a single positive record (used when issuance
// fails after registration).
func (m *DeviceManager) RevokeBrowserSession(browserID, sessionID string) {
	if m == nil || browserID == "" || sessionID == "" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.browserSessions[sessionID]
	if ok && rec.browserID == browserID {
		delete(m.browserSessions, sessionID)
	}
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

func (m *DeviceManager) scheduleNextPollLocked(tx *deviceTransaction, now time.Time, delay time.Duration) time.Duration {
	delay = safeDelay(delay)
	tx.nextPollAt = now.Add(delay)
	return delay
}

// Status is demand-driven: only an allowed, due status request performs one
// upstream poll. Concurrent/in-flight or too-early calls do not amplify polls.
// The poll uses a transaction-scoped context whose cancel is stored so cancel,
// logout and shutdown abort the network call immediately.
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
	if tx.completed != nil {
		m.mu.Unlock()
		return DevicePairingResult{Status: "complete", Matched: true, Desktop: tx.desktop, ReturnTo: tx.returnTo}
	}
	if tx.inFlight {
		m.mu.Unlock()
		return DevicePairingResult{Status: "pending", RetryAfter: safeDelay(tx.interval), Matched: true}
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
	pollCtx, cancelPoll := context.WithTimeout(ctx, devicePollTimeout)
	tx.pollCancel = cancelPoll
	m.mu.Unlock()

	result := m.client.PollDeviceToken(pollCtx, deviceCode)
	cancelPoll()

	now = m.nowUTC()
	m.mu.Lock()
	defer m.mu.Unlock()
	current, stillExists := m.txs[txID]
	if !stillExists || current != tx {
		// Cancelled, replaced, expired, logged out or shut down while the
		// upstream request was in flight. Never retain or issue the session.
		if result.Session != nil {
			result.Session = nil
		}
		return DevicePairingResult{Status: "expired", Matched: true}
	}
	tx.inFlight = false
	tx.pollCancel = nil
	if !now.Before(tx.expiresAt) {
		m.removeTxLocked(txID)
		return DevicePairingResult{Status: "expired", Matched: true}
	}
	switch result.Status {
	case DevicePollPending:
		tx.transientFailures = 0
		delay := m.scheduleNextPollLocked(tx, now, tx.interval)
		return DevicePairingResult{Status: "pending", RetryAfter: delay, Matched: true}
	case DevicePollSlowDown:
		tx.transientFailures = 0
		tx.interval = safeAddDuration(tx.interval, 5*time.Second)
		delay := m.scheduleNextPollLocked(tx, now, tx.interval)
		return DevicePairingResult{Status: "pending", RetryAfter: delay, Matched: true}
	case DevicePollComplete:
		if result.Session == nil {
			m.removeTxLocked(txID)
			return DevicePairingResult{Status: "error", ErrorCode: "identity_verification_failed", Matched: true}
		}
		tx.deviceCode = ""
		tx.completed = result.Session
		return DevicePairingResult{Status: "complete", Matched: true, Desktop: tx.desktop, ReturnTo: tx.returnTo}
	case DevicePollDenied:
		m.removeTxLocked(txID)
		return DevicePairingResult{Status: "denied", ErrorCode: "access_denied", Matched: true}
	case DevicePollExpired:
		m.removeTxLocked(txID)
		return DevicePairingResult{Status: "expired", Matched: true}
	case DevicePollTransient:
		tx.transientFailures++
		if tx.transientFailures >= maxTransientFailures {
			m.removeTxLocked(txID)
			return DevicePairingResult{Status: "error", ErrorCode: "provider_unavailable", Matched: true}
		}
		backoff := exponentialBackoff(tx.interval, tx.transientFailures, result.RetryAfter)
		delay := m.scheduleNextPollLocked(tx, now, backoff)
		return DevicePairingResult{Status: "pending", RetryAfter: delay, Matched: true}
	default:
		code := sanitizeErrorCode(result.ErrorCode)
		m.removeTxLocked(txID)
		return DevicePairingResult{Status: "error", ErrorCode: code, Matched: true}
	}
}

// TakeCompleted atomically consumes a completed transaction exactly once. It
// must be called while the HTTP layer's short finalization lock is held so a
// concurrent cancel/logout either removes the completed proof before this call
// or clears the issued session/desktop generation after finalization.
func (m *DeviceManager) TakeCompleted(txID, bindingSecret string, desktop DeviceBinding) (*AuthSession, bool) {
	if m == nil {
		return nil, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanupLocked(m.nowUTC())
	tx, ok := m.txs[txID]
	if !ok {
		return nil, false
	}
	_, allowed := m.checkBindingLocked(tx, bindingSecret, desktop)
	if !allowed || tx.completed == nil {
		return nil, false
	}
	session := tx.completed
	m.removeTxLocked(txID)
	return session, true
}

// Cancel deletes a matching transaction immediately and cancels any in-flight
// provider poll. A wrong binding cannot cancel another browser's transaction.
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
	m.removeTxLocked(txID)
	return true, true
}

// CancelBinding cancels a transaction using only its browser binding secret
// (the stable sealed browser credential).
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
	m.removeTxLocked(txID)
	return true
}

// CancelBrowser cancels the active transaction and any in-progress start for
// this browser session. Reservation tokens are invalidated so a provider start
// returning later cannot be inserted.
func (m *DeviceManager) CancelBrowser(browserID string) {
	if m == nil || browserID == "" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if res, ok := m.reservations[browserID]; ok {
		res.cancel()
		delete(m.reservations, browserID)
	}
	if id, ok := m.browserTx[browserID]; ok {
		m.removeTxLocked(id)
	}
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
			m.removeTxLocked(id)
		}
	}
}

// Shutdown marks the manager closed, cancels all in-flight provider calls,
// clears pending secrets and prevents any late start insertion.
func (m *DeviceManager) Shutdown() {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed = true
	for browserID, res := range m.reservations {
		res.cancel()
		delete(m.reservations, browserID)
	}
	for id := range m.txs {
		m.removeTxLocked(id)
	}
	for id := range m.browserSessions {
		delete(m.browserSessions, id)
	}
}

// ActiveCount returns the number of live transactions and in-progress starts
// after cleanup.
func (m *DeviceManager) ActiveCount() int {
	if m == nil {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanupLocked(m.nowUTC())
	return m.activeSlotsLocked()
}
