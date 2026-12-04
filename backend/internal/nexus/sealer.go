// Package nexus connects the Workspace to Masih Awam Nexus: the OpenID Connect client that links a Workspace account
// to the person's Masih Awam account (code + PKCE, confidential client), and the calls to the Nexus chat API.
package nexus

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
)

const sealVersion = "v1"

// Sealer encrypts tokens at rest with AES-256-GCM. Its key is derived from the client secret, so there is no extra
// secret to manage; rotating the secret simply asks everyone to connect again.
type Sealer struct{ aead cipher.AEAD }

// NewSealer derives the key from secret with HKDF-SHA256.
func NewSealer(secret string) (*Sealer, error) {
	key, err := hkdf.Key(sha256.New, []byte(secret), nil, "workspace nexus tokens", 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Sealer{aead: aead}, nil
}

var enc = base64.RawURLEncoding

// Seal returns "v1.<nonce>.<ciphertext>".
func (s *Sealer) Seal(plaintext string) (string, error) {
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return sealVersion + "." + enc.EncodeToString(nonce) + "." + enc.EncodeToString(s.aead.Seal(nil, nonce, []byte(plaintext), nil)), nil
}

// ErrUnsealable means the value was tampered with, sealed with another key, or is not a sealed value.
var ErrUnsealable = errors.New("cannot open sealed value")

// Open reverses Seal.
func (s *Sealer) Open(sealed string) (string, error) {
	parts := strings.Split(sealed, ".")
	if len(parts) != 3 || parts[0] != sealVersion {
		return "", ErrUnsealable
	}
	nonce, err1 := enc.DecodeString(parts[1])
	body, err2 := enc.DecodeString(parts[2])
	if err1 != nil || err2 != nil || len(nonce) != s.aead.NonceSize() {
		return "", ErrUnsealable
	}
	out, err := s.aead.Open(nil, nonce, body, nil)
	if err != nil {
		return "", ErrUnsealable
	}
	return string(out), nil
}
