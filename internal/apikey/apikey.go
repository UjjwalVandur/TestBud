// Package apikey generates and hashes TestBud API keys.
//
// Keys look like "tb_<48 hex chars>" (192 bits of entropy). Only the SHA-256
// hash is stored; the plaintext is returned to the user once at creation.
// A fast hash is appropriate here because keys are high-entropy random
// values, not user-chosen passwords.
package apikey

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

const (
	// Prefix marks TestBud keys so they are recognisable (e.g. by secret scanners).
	Prefix = "tb_"
	// DisplayPrefixLen is how many leading characters are stored for display.
	DisplayPrefixLen = 8
	randomBytes      = 24
)

// Generated is a freshly created key. Plaintext must only be shown once.
type Generated struct {
	Plaintext     string
	DisplayPrefix string
	Hash          string
}

// Generate creates a new random API key.
func Generate() (Generated, error) {
	buf := make([]byte, randomBytes)
	if _, err := rand.Read(buf); err != nil {
		return Generated{}, fmt.Errorf("generate api key: %w", err)
	}
	plain := Prefix + hex.EncodeToString(buf)
	return Generated{
		Plaintext:     plain,
		DisplayPrefix: plain[:DisplayPrefixLen],
		Hash:          Hash(plain),
	}, nil
}

// Hash returns the hex-encoded SHA-256 of a plaintext key.
func Hash(plaintext string) string {
	sum := sha256.Sum256([]byte(plaintext))
	return hex.EncodeToString(sum[:])
}
