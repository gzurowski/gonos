package server

import (
	"crypto/cipher"

	"github.com/gzurowski/gonos/internal/subsonic"
)

const tokenKeyLabel = "gonos-token/v1"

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
func (ts *tokenSealer) seal(creds subsonic.Credentials) (string, error) {
	return sealPayload(ts.aead, tokenPayload{User: creds.User, Hash: creds.Hash, Salt: creds.Salt})
}

// open returns the credentials in token.
// It fails unless seal made the token with the same secret.
func (ts *tokenSealer) open(token string) (subsonic.Credentials, error) {
	var p tokenPayload
	if err := openPayload(ts.aead, token, &p); err != nil {
		return subsonic.Credentials{}, err
	}
	return subsonic.Credentials{User: p.User, Hash: p.Hash, Salt: p.Salt}, nil
}
