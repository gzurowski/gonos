package server

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
)

const keySize = 32 // bytes, for AES-256

var sealEncoding = base64.RawURLEncoding.Strict()

// Each label derives a separate key from the same secret.
func newAEAD(secret []byte, label string) (cipher.AEAD, error) {
	key, err := hkdf.Key(sha256.New, secret, nil, label, keySize)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	// Seal puts a random nonce in front of the ciphertext, and Open reads it from there.
	return cipher.NewGCMWithRandomNonce(block)
}

func sealPayload(aead cipher.AEAD, payload any) (string, error) {
	plain, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	return sealEncoding.EncodeToString(aead.Seal(nil, nil, plain, nil)), nil
}

func openPayload(aead cipher.AEAD, value string, dst any) error {
	sealed, err := sealEncoding.DecodeString(value)
	if err != nil {
		return err
	}
	plain, err := aead.Open(nil, nil, sealed, nil)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(plain, dst); err != nil {
		return fmt.Errorf("decode payload: %w", err)
	}
	return nil
}
