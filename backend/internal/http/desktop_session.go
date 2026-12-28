package httpapi

import (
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

type desktopSessionState struct {
	Generation  string
	SessionHash string
	UserID      string
	ExpiresAt   time.Time
}

// desktopSessionRegistry tracks the live desktop session generation for each
// desktop instance. A fresh login rotates generation and session hash, making
// pending GitHub handoffs from an older session unusable.
type desktopSessionRegistry struct {
	mu    sync.Mutex
	items map[string]desktopSessionState
	now   func() time.Time
}

func newDesktopSessionRegistry() *desktopSessionRegistry {
	return &desktopSessionRegistry{items: make(map[string]desktopSessionState), now: func() time.Time { return time.Now().UTC() }}
}

func (r *desktopSessionRegistry) activate(instanceID, sessionHash, userID string, expiresAt time.Time) (string, error) {
	generation, err := launch.RandomHex(24)
	if err != nil {
		return "", err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !expiresAt.After(r.now()) {
		expiresAt = r.now().Add(ssoSessionMaxAge * time.Second)
	}
	r.items[instanceID] = desktopSessionState{
		Generation:  generation,
		SessionHash: sessionHash,
		UserID:      userID,
		ExpiresAt:   expiresAt,
	}
	return generation, nil
}

// bindOrRefresh validates an already-live session cookie for an instance that
// has no registry entry yet (for example a persisted WebView session). It never
// replaces a different active generation/hash.
func (r *desktopSessionRegistry) bindOrRefresh(instanceID, generation, sessionHash, userID string, expiresAt time.Time) bool {
	if instanceID == "" || generation == "" || sessionHash == "" || userID == "" {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	state, ok := r.items[instanceID]
	if ok {
		if !now.Before(state.ExpiresAt) {
			delete(r.items, instanceID)
			return false
		}
		if !constantTimeStringEqual(state.Generation, generation) ||
			!constantTimeStringEqual(state.SessionHash, sessionHash) ||
			!constantTimeStringEqual(state.UserID, userID) {
			return false
		}
		if expiresAt.After(state.ExpiresAt) && expiresAt.After(now) {
			state.ExpiresAt = expiresAt
			r.items[instanceID] = state
		}
		return true
	}
	if !expiresAt.After(now) {
		expiresAt = now.Add(ssoSessionMaxAge * time.Second)
	}
	r.items[instanceID] = desktopSessionState{
		Generation:  generation,
		SessionHash: sessionHash,
		UserID:      userID,
		ExpiresAt:   expiresAt,
	}
	return true
}

func (r *desktopSessionRegistry) isActive(instanceID, generation, sessionHash, userID string) bool {
	if instanceID == "" || generation == "" || sessionHash == "" || userID == "" {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	state, ok := r.items[instanceID]
	if !ok {
		return false
	}
	if !r.now().Before(state.ExpiresAt) {
		delete(r.items, instanceID)
		return false
	}
	return constantTimeStringEqual(state.Generation, generation) &&
		constantTimeStringEqual(state.SessionHash, sessionHash) &&
		constantTimeStringEqual(state.UserID, userID)
}

func (r *desktopSessionRegistry) revoke(instanceID string) {
	if instanceID == "" {
		return
	}
	r.mu.Lock()
	delete(r.items, instanceID)
	r.mu.Unlock()
}

func constantTimeStringEqual(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	var diff byte
	for i := 0; i < len(a); i++ {
		diff |= a[i] ^ b[i]
	}
	return diff == 0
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
	if creds, ok := s.desktopInstance(c); ok {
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
