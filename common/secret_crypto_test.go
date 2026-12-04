package common

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func withCryptoSecret(t *testing.T, secret string) {
	t.Helper()
	previous := CryptoSecret
	CryptoSecret = secret
	t.Cleanup(func() { CryptoSecret = previous })
}

func TestStoredSecretRoundTrip(t *testing.T) {
	withCryptoSecret(t, "unit-test-crypto-secret")

	for _, plain := range []string{
		"sk-upstream-key",
		"sk-first\nsk-second\nsk-third",
		`["sk-json-a","sk-json-b"]`,
		"中文密钥内容",
	} {
		stored, err := EncryptStoredSecret(plain)
		require.NoError(t, err)
		assert.True(t, IsEncryptedStoredSecret(stored))
		assert.NotContains(t, stored, plain)

		decrypted, err := DecryptStoredSecret(stored)
		require.NoError(t, err)
		assert.Equal(t, plain, decrypted)
	}
}

func TestStoredSecretUsesFreshNonce(t *testing.T) {
	withCryptoSecret(t, "unit-test-crypto-secret")

	first, err := EncryptStoredSecret("sk-same-key")
	require.NoError(t, err)
	second, err := EncryptStoredSecret("sk-same-key")
	require.NoError(t, err)
	assert.NotEqual(t, first, second, "each encryption must use a fresh nonce")
}

func TestDecryptStoredSecretPassesPlaintextThrough(t *testing.T) {
	withCryptoSecret(t, "unit-test-crypto-secret")

	decrypted, err := DecryptStoredSecret("sk-legacy-plaintext")
	require.NoError(t, err)
	assert.Equal(t, "sk-legacy-plaintext", decrypted)
}

func TestDecryptStoredSecretRejectsWrongSecret(t *testing.T) {
	withCryptoSecret(t, "first-secret")
	stored, err := EncryptStoredSecret("sk-upstream-key")
	require.NoError(t, err)

	CryptoSecret = "second-secret"
	_, err = DecryptStoredSecret(stored)
	assert.Error(t, err)
}

func TestDecryptStoredSecretRejectsTamperedValue(t *testing.T) {
	withCryptoSecret(t, "unit-test-crypto-secret")
	stored, err := EncryptStoredSecret("sk-upstream-key")
	require.NoError(t, err)

	tampered := stored[:len(stored)-2] + "AA"
	_, err = DecryptStoredSecret(tampered)
	assert.Error(t, err)

	_, err = DecryptStoredSecret(storedSecretPrefix + "not-base64!!")
	assert.Error(t, err)
}

func TestEncryptStoredSecretRequiresConfiguredSecret(t *testing.T) {
	withCryptoSecret(t, "")

	_, err := EncryptStoredSecret("sk-upstream-key")
	assert.True(t, errors.Is(err, ErrCryptoSecretMissing))

	encryptedEmpty, err := EncryptStoredSecret("")
	require.NoError(t, err)
	assert.Equal(t, "", encryptedEmpty)
}

func TestIsEncryptedStoredSecret(t *testing.T) {
	assert.True(t, IsEncryptedStoredSecret("enc:v1:abc"))
	assert.False(t, IsEncryptedStoredSecret("sk-upstream-key"))
	assert.False(t, IsEncryptedStoredSecret(""))
	assert.False(t, strings.HasPrefix("ENC:V1:abc", storedSecretPrefix))
}
