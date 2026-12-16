// Package security holds password hashing and random-token helpers.
package security

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/google/uuid"
	"golang.org/x/crypto/argon2"
)

const (
	// MaxPasswordLen caps password inputs before hashing to bound Argon2id CPU/memory work.
	MaxPasswordLen = 1024
	// retiredDefaultAdminPasswordHash is the SHA-256 hex of the retired public default password.
	retiredDefaultAdminPasswordHash = "5d5a02b1c8aa022dfec1e6708aa9aaf9e558d3bf0af311e47bae634ce884caee"
)

var (
	ErrPasswordEmpty   = errors.New("password is required")
	ErrPasswordTooLong = errors.New("password must be at most 1024 characters")
	ErrPasswordRetired = errors.New("password cannot use the retired public default password")
)

// ValidateAdminPassword enforces non-empty/maximum length and rejects the retired public default password.
func ValidateAdminPassword(password string) error {
	if password == "" {
		return ErrPasswordEmpty
	}
	if len(password) > MaxPasswordLen {
		return ErrPasswordTooLong
	}
	sum := sha256.Sum256([]byte(password))
	if hex.EncodeToString(sum[:]) == retiredDefaultAdminPasswordHash {
		return ErrPasswordRetired
	}
	return nil
}

type params struct {
	time    uint32
	memory  uint32
	threads uint8
	keyLen  uint32
	saltLen uint32
}

// OWASP-recommended argon2id baseline.
var defaultParams = params{time: 3, memory: 64 * 1024, threads: 2, keyLen: 32, saltLen: 16}

// maxMemoryKiB bounds the cost a stored hash may ask for, so a corrupted row cannot exhaust memory.
const maxMemoryKiB = 1 << 20

// HashPassword returns a PHC-format argon2id hash.
func HashPassword(password string) (string, error) {
	salt := make([]byte, defaultParams.saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	p := defaultParams
	key := argon2.IDKey([]byte(password), salt, p.time, p.memory, p.threads, p.keyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, p.memory, p.time, p.threads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key)), nil
}

// VerifyPassword reports whether password matches the encoded hash. Malformed hashes never match.
func VerifyPassword(encoded, password string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false
	}
	var p params
	var threads uint32
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.memory, &p.time, &threads); err != nil {
		return false
	}
	if threads == 0 || threads > 255 || p.time == 0 || p.memory == 0 || p.memory > maxMemoryKiB {
		return false
	}
	p.threads = uint8(threads)
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(want) == 0 {
		return false
	}
	got := argon2.IDKey([]byte(password), salt, p.time, p.memory, p.threads, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}

var (
	dummyOnce sync.Once
	dummyHash string
)

// BurnPasswordCheck spends the same time as a real verification. Call it when the account does not
// exist so response timing does not reveal which emails are registered.
func BurnPasswordCheck(password string) {
	dummyOnce.Do(func() {
		dummyHash, _ = HashPassword("masihawam-timing-pad")
	})
	VerifyPassword(dummyHash, password)
}

// RandomToken returns n random bytes as unpadded base64url.
func RandomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// HashToken is the stored form of a high-entropy secret (codes, session ids, refresh tokens, client secrets).
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// EqualHashes compares two stored token hashes in constant time.
func EqualHashes(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

func NewID() string { return uuid.NewString() }
