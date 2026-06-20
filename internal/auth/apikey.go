package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"

	"github.com/google/uuid"
)

var (
	ErrInvalidAPIKey          = errors.New("invalid API key")
	ErrAPIKeyEncryptionFailed = errors.New("API key encryption failed")
	ErrAPIKeyDecryptionFailed = errors.New("API key decryption failed")
)

// GenerateAPIKey creates a new UUID-based API key.
// Returns the raw key (to send to client) and its SHA-256 hash (for DB lookup).
func GenerateAPIKey() (rawKey string, keyHash string, err error) {
	apiKeyUUID, err := uuid.NewRandom()
	if err != nil {
		return "", "", fmt.Errorf("failed to generate UUID: %w", err)
	}

	rawKey = apiKeyUUID.String()
	keyHash = HashAPIKey(rawKey)

	return rawKey, keyHash, nil
}

// HashAPIKey creates a SHA-256 hash of an API key for secure lookups.
func HashAPIKey(rawKey string) string {
	hash := sha256.Sum256([]byte(rawKey))
	return hex.EncodeToString(hash[:])
}

// DeriveEncryptionKey derives a 32-byte AES-256 key from any length secret
// using SHA-256 hashing. This ensures consistent key strength regardless of
// input secret length.
func DeriveEncryptionKey(secret string) []byte {
	hash := sha256.Sum256([]byte(secret))
	return hash[:]
}

// EncryptAPIKey encrypts an API key using AES-GCM for secure storage.
func EncryptAPIKey(key, secret string) (string, error) {
	derivedKey := DeriveEncryptionKey(secret)

	block, err := aes.NewCipher(derivedKey)
	if err != nil {
		return "", ErrAPIKeyEncryptionFailed
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", ErrAPIKeyEncryptionFailed
	}

	// Create a nonce (number used once)
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", ErrAPIKeyEncryptionFailed
	}

	// Encrypt and prepend nonce (nonce + ciphertext)
	ciphertext := gcm.Seal(nonce, nonce, []byte(key), nil)

	// Encode as base64 for storage
	return base64.StdEncoding.EncodeToString(ciphertext), nil
}

// DecryptAPIKey decrypts an API key using AES-GCM.
func DecryptAPIKey(encrypted, secret string) (string, error) {
	derivedKey := DeriveEncryptionKey(secret)

	// Decode from base64
	ciphertext, err := base64.StdEncoding.DecodeString(encrypted)
	if err != nil {
		return "", ErrAPIKeyDecryptionFailed
	}

	block, err := aes.NewCipher(derivedKey)
	if err != nil {
		return "", ErrAPIKeyDecryptionFailed
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", ErrAPIKeyDecryptionFailed
	}

	nonceSize := gcm.NonceSize()
	if len(ciphertext) < nonceSize {
		return "", ErrAPIKeyDecryptionFailed
	}

	// Extract nonce and ciphertext
	nonce, ciphertextData := ciphertext[:nonceSize], ciphertext[nonceSize:]

	// Decrypt
	plaintext, err := gcm.Open(nil, nonce, ciphertextData, nil)
	if err != nil {
		return "", ErrAPIKeyDecryptionFailed
	}

	return string(plaintext), nil
}
