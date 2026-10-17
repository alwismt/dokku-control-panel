package security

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

const secretVersion = "v1"

func secretKey(secret string) []byte {
	// Prefix is intentionally stable ("dokku-ui:...") so existing secret_cipher rows remain decryptable after product rename.
	sum := sha256.Sum256([]byte("dokku-ui:servers:v1:" + secret))
	return sum[:]
}

func EncryptSecret(plaintext, betterAuthSecret string) (string, error) {
	block, err := aes.NewCipher(secretKey(betterAuthSecret))
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	iv := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(iv); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nil, iv, []byte(plaintext), nil)
	tagStart := len(sealed) - gcm.Overhead()
	enc := base64.RawURLEncoding
	return fmt.Sprintf("%s.%s.%s.%s", secretVersion, enc.EncodeToString(iv), enc.EncodeToString(sealed[tagStart:]), enc.EncodeToString(sealed[:tagStart])), nil
}

func DecryptSecret(payload, betterAuthSecret string) (string, error) {
	parts := strings.Split(payload, ".")
	if len(parts) != 4 || parts[0] != secretVersion {
		return "", errors.New("unrecognized encrypted secret format")
	}
	enc := base64.RawURLEncoding
	iv, err := enc.DecodeString(parts[1])
	if err != nil {
		return "", err
	}
	tag, err := enc.DecodeString(parts[2])
	if err != nil {
		return "", err
	}
	data, err := enc.DecodeString(parts[3])
	if err != nil {
		return "", err
	}
	if len(iv) != 12 || len(tag) != 16 {
		return "", errors.New("corrupt encrypted secret")
	}
	block, err := aes.NewCipher(secretKey(betterAuthSecret))
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	sealed := append(append([]byte{}, data...), tag...)
	plain, err := gcm.Open(nil, iv, sealed, nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}
