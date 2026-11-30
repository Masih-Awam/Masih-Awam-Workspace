package domain

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
)

// RFC 7636: a verifier is 43-128 characters from the unreserved set.
const (
	minVerifierLen = 43
	maxVerifierLen = 128
	// A S256 challenge is the unpadded base64url of 32 bytes.
	challengeLen = 43
)

func isUnreserved(r byte) bool {
	switch {
	case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		return true
	}
	return r == '-' || r == '.' || r == '_' || r == '~'
}

// ValidChallenge reports whether c has the shape of a S256 code challenge.
func ValidChallenge(c string) bool {
	if len(c) != challengeLen {
		return false
	}
	for i := 0; i < len(c); i++ {
		b := c[i]
		if !(isUnreserved(b) && b != '.' && b != '~') {
			return false
		}
	}
	return true
}

// VerifyS256 checks verifier against a stored S256 challenge in constant time.
func VerifyS256(verifier, challenge string) bool {
	if len(verifier) < minVerifierLen || len(verifier) > maxVerifierLen {
		return false
	}
	for i := 0; i < len(verifier); i++ {
		if !isUnreserved(verifier[i]) {
			return false
		}
	}
	sum := sha256.Sum256([]byte(verifier))
	computed := base64.RawURLEncoding.EncodeToString(sum[:])
	return subtle.ConstantTimeCompare([]byte(computed), []byte(challenge)) == 1
}
