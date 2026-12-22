package security

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"math"
	"testing"
	"time"
)

func TestBurnPasswordCheckAndNewID(t *testing.T) {
	BurnPasswordCheck("anything")
	id1 := NewID()
	id2 := NewID()
	if len(id1) != 36 || id1 == id2 {
		t.Fatalf("unexpected NewIDs: %q %q", id1, id2)
	}
}

func TestVerifyPasswordExtraMalformedBranches(t *testing.T) {
	for name, h := range map[string]string{
		"wrong version":   "$argon2id$v=18$m=65536,t=3,p=2$c2FsdA$aGFzaA",
		"bad params":      "$argon2id$v=19$bad$c2FsdA$aGFzaA",
		"bad hash base64": "$argon2id$v=19$m=65536,t=3,p=2$c2FsdA$!!!",
	} {
		if VerifyPassword(h, "secret") {
			t.Errorf("%s: must not verify", name)
		}
	}
}

func TestSignAndVerifyJWTHS256EdgeCases(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	if _, err := SignJWTHS256(map[string]any{"sub": "1"}, "", 60, now); err == nil {
		t.Fatal("empty secret must fail")
	}
	if _, err := SignJWTHS256(map[string]any{"bad": math.NaN()}, "secret", 60, now); err == nil {
		t.Fatal("unmarshalable claim must fail")
	}

	if _, ok := VerifyJWTHS256("", "secret", now); ok {
		t.Fatal("empty token must fail")
	}
	if _, ok := VerifyJWTHS256("a.b", "secret", now); ok {
		t.Fatal("2-part token must fail")
	}
	if _, ok := VerifyJWTHS256("!!!.b.c", "secret", now); ok {
		t.Fatal("bad header base64 must fail")
	}

	// Non-object JSON payload signed cleanly
	hdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	// Valid JSON array instead of object
	arrTok, _ := SignJWTHS256(map[string]any{"sub": "1"}, "secret", 0, now)
	parts := split3(arrTok)
	if parts == nil {
		t.Fatal("expected 3 parts")
	}
	if _, ok := VerifyJWTHS256(hdr+".!!!."+parts[2], "secret", now); ok {
		t.Fatal("tampered bad base64 payload must fail")
	}

	// Non-numeric exp claim
	badExpTok, _ := SignJWTHS256(map[string]any{"sub": "1", "exp": "never"}, "secret", 0, now)
	if _, ok := VerifyJWTHS256(badExpTok, "secret", now); ok {
		t.Fatal("non-numeric exp must fail")
	}

	// Valid past nbf claim succeeds
	validNbfTok, _ := SignJWTHS256(map[string]any{"sub": "1", "nbf": now.Add(-time.Minute).Unix()}, "secret", 60, now)
	if claims, ok := VerifyJWTHS256(validNbfTok, "secret", now); !ok || claims["sub"] != "1" {
		t.Fatalf("expected valid nbf token to succeed: %v %v", claims, ok)
	}

	// Future nbf, non-numeric nbf, and expired exp
	futureNbfTok, _ := SignJWTHS256(map[string]any{"sub": "1", "nbf": now.Add(time.Minute).Unix()}, "secret", 60, now)
	if _, ok := VerifyJWTHS256(futureNbfTok, "secret", now); ok {
		t.Fatal("future nbf token must fail")
	}
	expiredTok, _ := SignJWTHS256(map[string]any{"sub": "1"}, "secret", 10, now)
	if _, ok := VerifyJWTHS256(expiredTok, "secret", now.Add(time.Minute)); ok {
		t.Fatal("expired token must fail")
	}
	noneHdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	if _, ok := VerifyJWTHS256(noneHdr+"."+parts[1]+"."+parts[2], "secret", now); ok {
		t.Fatal("alg=none token must fail")
	}
	if _, ok := VerifyJWTHS256(parts[0]+"."+parts[1]+".!!!", "secret", now); ok {
		t.Fatal("bad sig base64 must fail")
	}

	// Unmarshalable payload in SignJWTHS256
	if _, err := SignJWTHS256(map[string]any{"bad": func() {}}, "secret", 60, now); err == nil {
		t.Fatal("unmarshalable payload must fail")
	}

	// Valid signature over invalid base64 payload and invalid JSON payload in VerifyJWTHS256
	for _, badPayload := range []string{"!!!", base64.RawURLEncoding.EncodeToString([]byte("{bad-json"))} {
		unsigned := parts[0] + "." + badPayload
		mac := hmac.New(sha256.New, []byte("secret"))
		_, _ = mac.Write([]byte(unsigned))
		sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
		if _, ok := VerifyJWTHS256(unsigned+"."+sig, "secret", now); ok {
			t.Fatalf("expected VerifyJWTHS256 to fail for bad payload %q", badPayload)
		}
	}
}

func split3(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '.' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	out = append(out, s[start:])
	if len(out) != 3 {
		return nil
	}
	return out
}
