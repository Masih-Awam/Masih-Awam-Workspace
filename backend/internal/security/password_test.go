package security

import (
	"strings"
	"testing"
)

func TestPasswordRoundTrip(t *testing.T) {
	hash, err := HashPassword("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$") || strings.Contains(hash, "correct horse") {
		t.Fatalf("unexpected hash format: %s", hash)
	}
	if !VerifyPassword(hash, "correct horse battery") {
		t.Fatal("right password rejected")
	}
	if VerifyPassword(hash, "correct horse batter") {
		t.Fatal("wrong password accepted")
	}
	other, _ := HashPassword("correct horse battery")
	if other == hash {
		t.Fatal("salt must make hashes differ")
	}
}

func TestVerifyRejectsMalformedHashes(t *testing.T) {
	for name, h := range map[string]string{
		"empty":        "",
		"plaintext":    "secret",
		"wrong algo":   "$argon2i$v=19$m=65536,t=3,p=2$c2FsdA$aGFzaA",
		"huge memory":  "$argon2id$v=19$m=4294967295,t=3,p=2$c2FsdA$aGFzaA",
		"zero threads": "$argon2id$v=19$m=65536,t=3,p=0$c2FsdA$aGFzaA",
		"bad base64":   "$argon2id$v=19$m=65536,t=3,p=2$!!$!!",
		"empty hash":   "$argon2id$v=19$m=65536,t=3,p=2$c2FsdA$",
	} {
		if VerifyPassword(h, "secret") {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestTokens(t *testing.T) {
	a, _ := RandomToken(32)
	b, _ := RandomToken(32)
	if a == b || len(a) != 43 {
		t.Fatalf("tokens must be unique 43-char base64url, got %q %q", a, b)
	}
	if HashToken(a) == a || !EqualHashes(HashToken(a), HashToken(a)) || EqualHashes(HashToken(a), HashToken(b)) {
		t.Fatal("hash helpers misbehave")
	}
}

func TestValidateAdminPassword(t *testing.T) {
	if err := ValidateAdminPassword(""); err != ErrPasswordEmpty {
		t.Fatalf("expected ErrPasswordEmpty, got %v", err)
	}
	if err := ValidateAdminPassword("short"); err != nil {
		t.Fatalf("expected short password to be allowed, got %v", err)
	}
	if err := ValidateAdminPassword(strings.Repeat("a", MaxPasswordLen+1)); err != ErrPasswordTooLong {
		t.Fatalf("expected ErrPasswordTooLong, got %v", err)
	}
	if err := ValidateAdminPassword("Secure" + "MasihAwam" + "Password99!"); err != ErrPasswordRetired {
		t.Fatalf("expected ErrPasswordRetired, got %v", err)
	}
	if err := ValidateAdminPassword("ValidStrongPass!2026"); err != nil {
		t.Fatalf("expected valid password to pass, got %v", err)
	}
}
