package security

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
)

// SHA256Hex returns lowercase hex-encoded SHA-256 digest of input.
func SHA256Hex(input string) string {
	sum := sha256.Sum256([]byte(input))
	return hex.EncodeToString(sum[:])
}

// GenerateOpaqueToken generates a cryptographically secure random token and its SHA-256 hash.
func GenerateOpaqueToken() (raw string, hash string, err error) {
	b := make([]byte, 32)
	if _, err = rand.Read(b); err != nil {
		return "", "", fmt.Errorf("generate random token: %w", err)
	}
	raw = base64.RawURLEncoding.EncodeToString(b)
	return raw, SHA256Hex(raw), nil
}

// GenerateDeliveryAPIKey creates a prefixed delivery key (lh_live_<prefix>_<secret>),
// returning the full plaintext key, safe display prefix, and SHA-256 hash.
func GenerateDeliveryAPIKey() (fullKey, prefix, hash string, err error) {
	prefixBytes := make([]byte, 4)
	if _, err = rand.Read(prefixBytes); err != nil {
		return "", "", "", fmt.Errorf("generate key prefix: %w", err)
	}
	secretBytes := make([]byte, 24)
	if _, err = rand.Read(secretBytes); err != nil {
		return "", "", "", fmt.Errorf("generate key secret: %w", err)
	}
	prefix = "lh_live_" + hex.EncodeToString(prefixBytes)
	fullKey = prefix + "_" + base64.RawURLEncoding.EncodeToString(secretBytes)
	return fullKey, prefix, SHA256Hex(fullKey), nil
}
