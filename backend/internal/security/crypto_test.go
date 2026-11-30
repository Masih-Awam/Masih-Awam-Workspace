package security

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestPasswordHashingArgon2idAndBcrypt(t *testing.T) {
	argonHash, err := HashPassword("SuperSecret123!")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !strings.HasPrefix(argonHash, "$argon2id$") {
		t.Fatalf("expected argon2id prefix, got %q", argonHash)
	}
	if !VerifyPasswordAny(argonHash, "SuperSecret123!") {
		t.Fatal("expected argon2id verification to pass")
	}
	if VerifyPasswordAny(argonHash, "WrongPassword") {
		t.Fatal("expected argon2id verification to fail on wrong password")
	}

	bcryptHash, err := HashPasswordBcrypt("SuperSecret123!")
	if err != nil {
		t.Fatalf("HashPasswordBcrypt: %v", err)
	}
	if !strings.HasPrefix(bcryptHash, "$2") {
		t.Fatalf("expected bcrypt prefix, got %q", bcryptHash)
	}
	if !VerifyPasswordAny(bcryptHash, "SuperSecret123!") {
		t.Fatal("expected bcrypt verification to pass")
	}
	if VerifyPasswordAny(bcryptHash, "WrongPassword") || VerifyPasswordAny("not-a-hash", "SuperSecret123!") {
		t.Fatal("expected wrong password and malformed hash to fail")
	}
}

func TestTokensAndJWTHS256(t *testing.T) {
	tok, err := RandomToken(32)
	if err != nil || len(tok) < 32 {
		t.Fatalf("RandomToken failed: err=%v tok=%q", err, tok)
	}
	h1 := HashToken(tok)
	h2 := HashToken(tok)
	if h1 != h2 || len(h1) != 64 {
		t.Fatalf("unexpected HashToken output: %q", h1)
	}

	now := time.Unix(1700000000, 0).UTC()
	secret := "top-secret-signing-key-32-chars!"
	jwtStr, err := SignJWTHS256(map[string]any{"sub": "user-1", "role": "HRAdmin"}, secret, 3600, now)
	if err != nil {
		t.Fatalf("SignJWTHS256: %v", err)
	}

	claims, valid := VerifyJWTHS256(jwtStr, secret, now.Add(10*time.Minute))
	if !valid || claims["sub"] != "user-1" || claims["role"] != "HRAdmin" {
		t.Fatalf("VerifyJWTHS256 failed: valid=%v claims=%#v", valid, claims)
	}

	// Wrong secret
	if _, ok := VerifyJWTHS256(jwtStr, "wrong-secret", now); ok {
		t.Fatal("expected wrong secret to fail")
	}

	// Tampered signature
	parts := strings.Split(jwtStr, ".")
	if _, ok := VerifyJWTHS256(parts[0]+"."+parts[1]+".tampered", secret, now); ok {
		t.Fatal("expected tampered signature to fail")
	}

	// Expired token
	if _, ok := VerifyJWTHS256(jwtStr, secret, now.Add(2*time.Hour)); ok {
		t.Fatal("expected expired JWT to fail")
	}

	// alg: none attack rejected
	noneHeader := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	nonePayload, _ := json.Marshal(map[string]any{"sub": "admin"})
	noneTok := noneHeader + "." + base64.RawURLEncoding.EncodeToString(nonePayload) + "."
	if _, ok := VerifyJWTHS256(noneTok, secret, now); ok {
		t.Fatal("expected alg:none JWT to be rejected")
	}

	// Future nbf rejected (RFC 7519)
	futureNbfTok, err := SignJWTHS256(map[string]any{"sub": "user-1", "nbf": now.Add(10 * time.Minute).Unix()}, secret, 3600, now)
	if err != nil {
		t.Fatalf("SignJWTHS256 with nbf failed: %v", err)
	}
	if _, ok := VerifyJWTHS256(futureNbfTok, secret, now); ok {
		t.Fatal("expected JWT with future nbf to be rejected")
	}
}

func TestHashPasswordBcryptRejectsOver72Bytes(t *testing.T) {
	if _, err := HashPasswordBcrypt(strings.Repeat("a", 73)); err == nil {
		t.Fatal("expected HashPasswordBcrypt to reject password > 72 bytes")
	}
}
