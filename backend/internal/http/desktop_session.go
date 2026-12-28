package httpapi

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/launch"
)

type desktopInstanceCreds struct {
	InstanceID string `json:"instanceId"`
	Generation string `json:"generation"`
}

type desktopSessionRecord struct {
	Generation  string
	SessionHash string
	UserID      string
	ExpiresAt   time.Time
	// Revoked records are permanent tombstones for the lifetime of the server
	// process; a revoked instance/generation can never be reactivated.
	Revoked bool
}

// desktopSessionRegistry is the authoritative generation/revocation registry
// for desktop sessions. Activation checks the current generation and tombstone
// state atomically; a missing entry is not accepted for existing sessions.
type desktopSessionRegistry struct {
	mu    sync.Mutex
	items map[string]desktopSessionRecord
	now   func() time.Time
}

func newDesktopSessionRegistry() *desktopSessionRegistry {
	return &desktopSessionRegistry{items: make(map[string]desktopSessionRecord), now: func() time.Time { return time.Now().UTC() }}
}

func (r *desktopSessionRegistry) activate(instanceID, expectedGeneration, sessionHash, userID string, expiresAt time.Time) (string, bool, error) {
	generation, err := launch.RandomHex(24)
	if err != nil {
		return "", false, err
	}
	return r.activateGeneration(instanceID, expectedGeneration, generation, sessionHash, userID, expiresAt)
}

// activateGeneration activates a login whose sealed session already binds the
// supplied next generation, so rotation remains atomic with session issuance.
func (r *desktopSessionRegistry) activateGeneration(instanceID, expectedGeneration, nextGeneration, sessionHash, userID string, expiresAt time.Time) (string, bool, error) {
	if instanceID == "" || expectedGeneration == "" || nextGeneration == "" || sessionHash == "" || userID == "" {
		return "", false, nil
	}
	if nextGeneration == expectedGeneration {
		return "", false, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	record, exists := r.items[instanceID]
	if exists {
		if record.Revoked {
			return "", false, nil
		}
		if record.Generation != "" && record.Generation != expectedGeneration {
			// The browser presented a stale generation after a newer login.
			return "", false, nil
		}
	}
	if !expiresAt.After(now) {
		expiresAt = now.Add(ssoSessionMaxAge * time.Second)
	}
	r.items[instanceID] = desktopSessionRecord{
		Generation:  nextGeneration,
		SessionHash: sessionHash,
		UserID:      userID,
		ExpiresAt:   expiresAt,
	}
	return nextGeneration, true, nil
}

// canActivate checks whether the presented desktop instance generation may
// complete a login. It refuses revoked instances and stale generations.
func (r *desktopSessionRegistry) canActivate(instanceID, generation string) bool {
	if instanceID == "" || generation == "" {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	record, exists := r.items[instanceID]
	if !exists {
		return true
	}
	if record.Revoked {
		return false
	}
	return record.Generation == "" || record.Generation == generation
}

func (r *desktopSessionRegistry) needsFreshInstance(creds desktopInstanceCreds) bool {
	if creds.InstanceID == "" || creds.Generation == "" {
		return true
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	record, exists := r.items[creds.InstanceID]
	if !exists {
		return false
	}
	if record.Revoked {
		return true
	}
	return record.Generation != "" && record.Generation != creds.Generation
}

func (r *desktopSessionRegistry) isRevoked(instanceID string) bool {
	if instanceID == "" {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	record, exists := r.items[instanceID]
	return exists && record.Revoked
}

func (r *desktopSessionRegistry) isActive(instanceID, generation, sessionHash, userID string) bool {
	if instanceID == "" || generation == "" || sessionHash == "" || userID == "" {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	record, exists := r.items[instanceID]
	if !exists || record.Revoked {
		return false
	}
	if !r.now().Before(record.ExpiresAt) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(record.Generation), []byte(generation)) == 1 &&
		subtle.ConstantTimeCompare([]byte(record.SessionHash), []byte(sessionHash)) == 1 &&
		subtle.ConstantTimeCompare([]byte(record.UserID), []byte(userID)) == 1
}

// revoke leaves a permanent tombstone; late polls or stale cookies can never
// reactivate the logged-out instance/generation.
func (r *desktopSessionRegistry) revoke(instanceID string) {
	if instanceID == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.items[instanceID] = desktopSessionRecord{
		ExpiresAt: r.now(),
		Revoked:   true,
	}
}

func (s *server) desktopInstance(c *fiber.Ctx) (desktopInstanceCreds, bool) {
	raw := c.Cookies(desktopInstanceCookie)
	if raw == "" || s.oidcRP == nil {
		return desktopInstanceCreds{}, false
	}
	plain, err := s.oidcRP.Open(raw)
	if err != nil {
		return desktopInstanceCreds{}, false
	}
	var payload desktopInstanceCreds
	if err := json.Unmarshal(plain, &payload); err != nil {
		return desktopInstanceCreds{}, false
	}
	if len(payload.InstanceID) < 32 || len(payload.Generation) < 32 {
		return desktopInstanceCreds{}, false
	}
	return payload, true
}

func (s *server) desktopInstanceID(c *fiber.Ctx) string {
	creds, ok := s.desktopInstance(c)
	if !ok {
		return ""
	}
	return creds.InstanceID
}

func (s *server) setDesktopInstanceCookie(c *fiber.Ctx, creds desktopInstanceCreds) error {
	if s.oidcRP == nil {
		return errors.New("oidc client unavailable")
	}
	raw, err := json.Marshal(creds)
	if err != nil {
		return err
	}
	sealed, err := s.oidcRP.Seal(raw)
	if err != nil {
		return err
	}
	c.Cookie(&fiber.Cookie{
		Name:     desktopInstanceCookie,
		Value:    sealed,
		Path:     "/api/v1",
		MaxAge:   ssoSessionMaxAge,
		HTTPOnly: true,
		Secure:   s.opt.SecureCookies || s.oidcRP.IsHTTPS(),
		SameSite: "Lax",
	})
	return nil
}

func (s *server) clearDesktopInstanceCookie(c *fiber.Ctx) {
	secure := s.opt.SecureCookies
	if s.oidcRP != nil && s.oidcRP.IsHTTPS() {
		secure = true
	}
	c.Cookie(&fiber.Cookie{
		Name:     desktopInstanceCookie,
		Value:    "",
		Path:     "/api/v1",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HTTPOnly: true,
		Secure:   secure,
		SameSite: "Lax",
	})
}

func (s *server) ensureDesktopInstance(c *fiber.Ctx) (desktopInstanceCreds, error) {
	if creds, ok := s.desktopInstance(c); ok && !s.desktopSessions.needsFreshInstance(creds) {
		return creds, nil
	}
	instanceID, err := launch.RandomHex(24)
	if err != nil {
		return desktopInstanceCreds{}, err
	}
	generation, err := launch.RandomHex(24)
	if err != nil {
		return desktopInstanceCreds{}, err
	}
	creds := desktopInstanceCreds{InstanceID: instanceID, Generation: generation}
	if err := s.setDesktopInstanceCookie(c, creds); err != nil {
		return desktopInstanceCreds{}, err
	}
	return creds, nil
}

func (s *server) desktopSessionExpiry(c *fiber.Ctx) time.Time {
	if sess, ok := s.readSSOSession(c); ok && !sess.ExpiresAt.IsZero() {
		return sess.ExpiresAt
	}
	return time.Now().UTC().Add(ssoSessionMaxAge * time.Second)
}
