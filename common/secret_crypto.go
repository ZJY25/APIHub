package common

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

// storedSecretPrefix marks secrets that are encrypted at rest. The version tag
// keeps a future algorithm or key rotation distinguishable from v1 ciphertext.
const storedSecretPrefix = "enc:v1:"

// ErrCryptoSecretMissing is returned when at-rest encryption is attempted
// without a configured secret. Encrypting with a random per-process key would
// make the data unreadable after a restart.
var ErrCryptoSecretMissing = errors.New("crypto secret is not configured")

// EncryptStoredSecret encrypts a value with AES-256-GCM. The key is derived from
// CryptoSecret, so every node sharing that secret can read the same rows.
func EncryptStoredSecret(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	aead, err := storedSecretAEAD()
	if err != nil {
		return "", err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := aead.Seal(nonce, nonce, []byte(plain), nil)
	return storedSecretPrefix + base64.StdEncoding.EncodeToString(sealed), nil
}

// DecryptStoredSecret reverses EncryptStoredSecret. Values without the prefix
// are historical plaintext and are returned unchanged.
func DecryptStoredSecret(stored string) (string, error) {
	if !IsEncryptedStoredSecret(stored) {
		return stored, nil
	}
	aead, err := storedSecretAEAD()
	if err != nil {
		return "", err
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(stored, storedSecretPrefix))
	if err != nil {
		return "", fmt.Errorf("decode stored secret: %w", err)
	}
	if len(raw) < aead.NonceSize() {
		return "", errors.New("stored secret is truncated")
	}
	plain, err := aead.Open(nil, raw[:aead.NonceSize()], raw[aead.NonceSize():], nil)
	if err != nil {
		return "", errors.New("stored secret cannot be decrypted with the current crypto secret")
	}
	return string(plain), nil
}

// IsEncryptedStoredSecret reports whether the value carries the at-rest prefix.
func IsEncryptedStoredSecret(value string) bool {
	return strings.HasPrefix(value, storedSecretPrefix)
}

func storedSecretAEAD() (cipher.AEAD, error) {
	if CryptoSecret == "" {
		return nil, ErrCryptoSecretMissing
	}
	key := sha256.Sum256([]byte(CryptoSecret))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
