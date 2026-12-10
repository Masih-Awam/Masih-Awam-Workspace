package httpapi

import (
	"encoding/json"
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/security"
)

type cryptoRequest struct {
	Operation string         `json:"operation"`
	Algorithm string         `json:"algorithm"`
	Input     string         `json:"input"`
	Hash      string         `json:"hash"`
	Bytes     int            `json:"bytes"`
	Payload   map[string]any `json:"payload"`
	Secret    string         `json:"secret"`
	ExpiresIn int64          `json:"expiresIn"`
}

func (s *server) cryptoOp(c *fiber.Ctx) error {
	if _, ok, err := s.requireUser(c); !ok {
		return err
	}
	var req cryptoRequest
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"ok": false, "message": "Invalid crypto request."})
	}

	switch req.Operation {
	case "hashPassword":
		if req.Input == "" {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"ok": false, "message": "Password input is required."})
		}
		if len(req.Input) > maxPasswordLen {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"ok": false, "message": "Password exceeds maximum length."})
		}
		var (
			hash string
			err  error
		)
		if req.Algorithm == "bcrypt" {
			hash, err = security.HashPasswordBcrypt(req.Input)
			if err != nil {
				return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"ok": false, "message": err.Error()})
			}
		} else {
			hash, err = security.HashPassword(req.Input)
		}
		if err != nil {
			slog.Error("crypto operation failed", append([]any{"path", c.Path(), "method", c.Method(), "op", req.Operation, "err", err}, traceLogFields(c)...)...)
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"ok": false, "message": "Could not hash password."})
		}
		return c.JSON(fiber.Map{"ok": true, "hash": hash})

	case "verifyPassword":
		if len(req.Input) > maxPasswordLen {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"ok": false, "message": "Password exceeds maximum length."})
		}
		return c.JSON(fiber.Map{"ok": true, "valid": security.VerifyPasswordAny(req.Hash, req.Input)})

	case "generateToken":
		n := req.Bytes
		if n <= 0 {
			n = 32
		}
		if n < 16 {
			n = 16
		}
		if n > 64 {
			n = 64
		}
		tok, err := security.RandomToken(n)
		if err != nil {
			slog.Error("crypto operation failed", append([]any{"path", c.Path(), "method", c.Method(), "op", req.Operation, "err", err}, traceLogFields(c)...)...)
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"ok": false, "message": "Could not generate token."})
		}
		return c.JSON(fiber.Map{"ok": true, "token": tok})

	case "hashToken":
		if req.Input == "" {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"ok": false, "message": "Token input is required."})
		}
		if len(req.Input) > 64*1024 {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"ok": false, "message": "Token input exceeds maximum length."})
		}
		return c.JSON(fiber.Map{"ok": true, "hash": security.HashToken(req.Input)})

	case "signJwt":
		if req.Secret == "" {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"ok": false, "message": "JWT secret is required."})
		}
		tok, err := security.SignJWTHS256(req.Payload, req.Secret, req.ExpiresIn, time.Now().UTC())
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"ok": false, "message": err.Error()})
		}
		return c.JSON(fiber.Map{"ok": true, "token": tok})

	case "verifyJwt":
		if req.Secret == "" {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"ok": false, "message": "JWT secret is required."})
		}
		if len(req.Input) > 64*1024 {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"ok": false, "message": "JWT input exceeds maximum length."})
		}
		claims, valid := security.VerifyJWTHS256(req.Input, req.Secret, time.Now().UTC())
		return c.JSON(fiber.Map{"ok": true, "valid": valid, "payload": claims})

	default:
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"ok": false, "message": "Unknown crypto operation."})
	}
}
