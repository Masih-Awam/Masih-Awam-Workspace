package security

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const bcryptCost = 12

// HashPasswordBcrypt returns a bcrypt hash with cost 12 for interoperability with legacy or external systems.
// Rejects passwords over 72 bytes to prevent silent bcrypt truncation (OWASP A02).
func HashPasswordBcrypt(password string) (string, error) {
	if len(password) > 72 {
		return "", errors.New("bcrypt passwords must be at most 72 bytes; use argon2id for longer passwords")
	}
	b, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// VerifyPasswordAny verifies password against either a PHC argon2id hash or a bcrypt hash.
func VerifyPasswordAny(encoded, password string) bool {
	switch {
	case strings.HasPrefix(encoded, "$argon2id$"):
		return VerifyPassword(encoded, password)
	case strings.HasPrefix(encoded, "$2a$"), strings.HasPrefix(encoded, "$2b$"), strings.HasPrefix(encoded, "$2y$"):
		return bcrypt.CompareHashAndPassword([]byte(encoded), []byte(password)) == nil
	default:
		return false
	}
}

// SignJWTHS256 signs a JSON payload as an HS256 JWT, setting iat and optional exp.
func SignJWTHS256(payload map[string]any, secret string, expiresInSeconds int64, now time.Time) (string, error) {
	if secret == "" {
		return "", errors.New("jwt secret is required")
	}
	claims := make(map[string]any, len(payload)+2)
	for k, v := range payload {
		claims[k] = v
	}
	claims["iat"] = now.UTC().Unix()
	if expiresInSeconds > 0 {
		claims["exp"] = now.UTC().Unix() + expiresInSeconds
	}

	headerBytes, err := json.Marshal(map[string]string{"alg": "HS256", "typ": "JWT"})
	if err != nil {
		return "", err
	}
	payloadBytes, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}

	unsigned := base64.RawURLEncoding.EncodeToString(headerBytes) + "." + base64.RawURLEncoding.EncodeToString(payloadBytes)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(unsigned))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return unsigned + "." + sig, nil
}

// VerifyJWTHS256 verifies an HS256 JWT signature and exp claim, rejecting "none" and non-HS256 headers.
func VerifyJWTHS256(token, secret string, now time.Time) (map[string]any, bool) {
	if secret == "" || token == "" {
		return nil, false
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, false
	}
	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, false
	}
	var header struct {
		Alg string `json:"alg"`
	}
	if err := json.Unmarshal(headerBytes, &header); err != nil || header.Alg != "HS256" {
		return nil, false
	}

	unsigned := parts[0] + "." + parts[1]
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(unsigned))
	expectedSig := mac.Sum(nil)

	gotSig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || subtle.ConstantTimeCompare(gotSig, expectedSig) != 1 {
		return nil, false
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, false
	}
	var claims map[string]any
	if err := json.Unmarshal(payloadBytes, &claims); err != nil || claims == nil {
		return nil, false
	}
	if expVal, hasExp := claims["exp"]; hasExp {
		expNum, ok := expVal.(float64)
		if !ok || now.UTC().Unix() >= int64(expNum) {
			return nil, false
		}
	}
	if nbfVal, hasNbf := claims["nbf"]; hasNbf {
		nbfNum, ok := nbfVal.(float64)
		if !ok || now.UTC().Unix() < int64(nbfNum) {
			return nil, false
		}
	}
	return claims, true
}
