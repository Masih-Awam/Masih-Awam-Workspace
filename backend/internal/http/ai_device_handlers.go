package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/nexus"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

const aiDeviceCookie = "mawam_ai_device"

// aiDeviceTx is the pending device authorization grant, sealed into an HttpOnly cookie so device_code never reaches the browser.
type aiDeviceTx struct {
	DeviceCode string    `json:"device_code"`
	Generation int64     `json:"gen"`
	Interval   int       `json:"interval"`
	Expires    time.Time `json:"exp"`
}

func (s *server) setDeviceCookie(c *fiber.Ctx, ai *assistant, tx aiDeviceTx) error {
	raw, _ := json.Marshal(tx)
	sealed, err := ai.sealer.Seal(string(raw))
	if err != nil {
		return err
	}
	c.Cookie(&fiber.Cookie{
		Name: aiDeviceCookie, Value: sealed, Path: aiTxPath, Expires: tx.Expires,
		HTTPOnly: true, Secure: s.opt.SecureCookies, SameSite: "Lax",
	})
	return nil
}

// aiDeviceStart begins an RFC 8628 Device Authorization flow for non-loopback Workspace origins.
func (s *server) aiDeviceStart(c *fiber.Ctx) error {
	user, ai, ok, err := s.requireAssistant(c)
	if !ok {
		return err
	}
	ctx := c.UserContext()
	unlock := ai.lock(user.ID)
	gen, err := ai.links.AdvanceNexusLinkGeneration(ctx, user.ID)
	unlock()
	if err != nil {
		return err
	}
	auth, err := ai.client.StartDeviceAuth(ctx)
	if err != nil {
		return assistantProblem(c, err)
	}
	tx := aiDeviceTx{
		DeviceCode: auth.DeviceCode,
		Generation: gen,
		Interval:   auth.Interval,
		Expires:    ai.now().Add(time.Duration(auth.ExpiresIn) * time.Second),
	}
	if err := s.setDeviceCookie(c, ai, tx); err != nil {
		return err
	}
	return c.JSON(fiber.Map{
		"user_code":                 auth.UserCode,
		"verification_uri":          auth.VerificationURI,
		"verification_uri_complete": auth.VerificationURIComplete,
		"expires_in":                auth.ExpiresIn,
		"interval":                  auth.Interval,
	})
}

// aiDevicePoll polls Nexus for completion of the sealed device authorization grant.
func (s *server) aiDevicePoll(c *fiber.Ctx) error {
	user, ai, ok, err := s.requireAssistant(c)
	if !ok {
		return err
	}
	raw, openErr := ai.sealer.Open(c.Cookies(aiDeviceCookie))
	var tx aiDeviceTx
	if openErr != nil || json.Unmarshal([]byte(raw), &tx) != nil || tx.DeviceCode == "" || ai.now().After(tx.Expires) {
		s.clearCookie(c, aiDeviceCookie, aiTxPath)
		return c.JSON(fiber.Map{"status": "expired"})
	}
	ctx := c.UserContext()
	tokens, who, err := ai.client.PollDevice(ctx, tx.DeviceCode)
	if err != nil {
		switch {
		case errors.Is(err, nexus.ErrAuthPending):
			return c.JSON(fiber.Map{"status": "pending", "interval": tx.Interval})
		case errors.Is(err, nexus.ErrSlowDown):
			tx.Interval += 5
			if sealErr := s.setDeviceCookie(c, ai, tx); sealErr != nil {
				return sealErr
			}
			return c.JSON(fiber.Map{"status": "pending", "interval": tx.Interval})
		case errors.Is(err, nexus.ErrAccessDenied):
			s.clearCookie(c, aiDeviceCookie, aiTxPath)
			return c.JSON(fiber.Map{"status": "denied"})
		case errors.Is(err, nexus.ErrExpiredToken):
			s.clearCookie(c, aiDeviceCookie, aiTxPath)
			return c.JSON(fiber.Map{"status": "expired"})
		case errors.Is(err, nexus.ErrIDToken), errors.Is(err, nexus.ErrUnauthorized):
			s.clearCookie(c, aiDeviceCookie, aiTxPath)
			slog.Warn("nexus device link refused", "err", err)
			return writeProblem(c, fiber.StatusBadGateway, "link_failed", "The connection could not be completed. Start again from the Workspace.")
		default:
			return assistantProblem(c, err)
		}
	}

	s.clearCookie(c, aiDeviceCookie, aiTxPath)
	unlock := ai.lock(user.ID)
	err = ai.saveIfGeneration(ctx, tx.Generation, user.ID, who, tokens)
	unlock()
	if errors.Is(err, store.ErrNexusLinkConflict) {
		if revokeErr := ai.client.Revoke(ctx, tokens.Refresh); revokeErr != nil {
			slog.Warn("revoking stale nexus device token failed", "err", revokeErr)
		}
		return writeProblem(c, fiber.StatusConflict, "link_stale", "This connection attempt was superseded by a newer sign-in or disconnect. Start again from the Workspace.")
	}
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"status": "connected", "email": who.Email})
}
