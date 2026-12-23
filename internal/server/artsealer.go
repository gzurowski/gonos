package server

import (
	"crypto/cipher"
	"encoding/json"
	"fmt"

	"github.com/gzurowski/gonos/internal/subsonic"
)

// artKeyLabel gives the art sealer a key of its own, so that a sealed cover is no token.
const artKeyLabel = "gonos-art/v1"

// artPayload is the JSON inside a sealed cover.
// Sonos keeps cover URLs, so a changed field name breaks the covers of saved favourites.
// The names are short, because the payload is a part of each cover URL.
type artPayload struct {
	User  string `json:"u"`
	Hash  string `json:"h"`
	Salt  string `json:"s"`
	Cover string `json:"c"`
}

// artSealer encrypts credentials and a cover art ID into a sealed cover, a part of a cover URL.
// The Sonos app sends no header with the request for a cover, so the URL must hold the login.
type artSealer struct {
	aead cipher.AEAD
}

// newArtSealer creates an art sealer from the given secret.
func newArtSealer(secret []byte) (*artSealer, error) {
	aead, err := newAEAD(secret, artKeyLabel)
	if err != nil {
		return nil, err
	}
	return &artSealer{aead: aead}, nil
}

// seal returns a sealed cover that holds the given credentials and cover art ID.
func (as *artSealer) seal(creds subsonic.Credentials, coverArtID string) (string, error) {
	plain, err := json.Marshal(artPayload{User: creds.User, Hash: creds.Hash, Salt: creds.Salt, Cover: coverArtID})
	if err != nil {
		return "", err
	}
	return sealEncoding.EncodeToString(as.aead.Seal(nil, nil, plain, nil)), nil
}

// open returns the credentials and the cover art ID in sealedCover.
// It fails unless seal made the value with the same secret.
func (as *artSealer) open(sealedCover string) (subsonic.Credentials, string, error) {
	sealed, err := sealEncoding.DecodeString(sealedCover)
	if err != nil {
		return subsonic.Credentials{}, "", err
	}
	plain, err := as.aead.Open(nil, nil, sealed, nil)
	if err != nil {
		return subsonic.Credentials{}, "", err
	}
	var p artPayload
	if err := json.Unmarshal(plain, &p); err != nil {
		return subsonic.Credentials{}, "", fmt.Errorf("decode payload: %w", err)
	}
	return subsonic.Credentials{User: p.User, Hash: p.Hash, Salt: p.Salt}, p.Cover, nil
}
