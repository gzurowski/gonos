package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
)

const (
	// tokenKeyLabel names what the key is used for.
	// Another use of the secret gets another label, and with it another key.
	tokenKeyLabel = "gonos-token/v1"
	keySize       = 32 // bytes, for AES-256
)

var sealEncoding = base64.RawURLEncoding.Strict()

// tokenPayload is the JSON inside a token.
// Sonos keeps tokens, so a changed field name invalidates all of them.
type tokenPayload struct {
	User string `json:"user"`
	Hash string `json:"hash"`
	Salt string `json:"salt"`
}

// tokenSealer encrypts credentials into tokens and decrypts them again.
type tokenSealer struct {
	aead cipher.AEAD
}

// newTokenSealer creates a token sealer from the given secret.
func newTokenSealer(secret []byte) (*tokenSealer, error) {
	aead, err := newAEAD(secret, tokenKeyLabel)
	if err != nil {
		return nil, err
	}
	return &tokenSealer{aead: aead}, nil
}

// seal returns a token that holds the given credentials.
func (ts *tokenSealer) seal(creds credentials) (string, error) {
	plain, err := json.Marshal(tokenPayload{User: creds.user, Hash: creds.hash, Salt: creds.salt})
	if err != nil {
		return "", err
	}
	return sealEncoding.EncodeToString(ts.aead.Seal(nil, nil, plain, nil)), nil
}

// open returns the credentials in token.
// It fails unless seal made the token with the same secret.
func (ts *tokenSealer) open(token string) (credentials, error) {
	sealed, err := sealEncoding.DecodeString(token)
	if err != nil {
		return credentials{}, err
	}
	plain, err := ts.aead.Open(nil, nil, sealed, nil)
	if err != nil {
		return credentials{}, err
	}
	var p tokenPayload
	if err := json.Unmarshal(plain, &p); err != nil {
		return credentials{}, fmt.Errorf("decode payload: %w", err)
	}
	return credentials{user: p.User, hash: p.Hash, salt: p.Salt}, nil
}

// newAEAD returns the cipher for one use of the secret. The label names the use.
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
