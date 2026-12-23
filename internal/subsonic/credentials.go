package subsonic

import (
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"net/url"
)

const (
	// apiVersion is the version of the Subsonic API used.
	//
	// See: https://opensubsonic.github.io/docs/subsonic-versions/
	apiVersion = "1.16.1"
	clientName = "gonos"
)

// Credentials holds a Subsonic login without the password.
// The server accepts the hash and its salt in place of the password.
//
// See: https://opensubsonic.github.io/docs/api-reference/#authentication
type Credentials struct {
	User string
	Hash string // sent as t: hex MD5 of password + salt
	Salt string // sent as s
}

// NewCredentials hashes the password with a new salt.
func NewCredentials(user, password string) Credentials {
	salt := rand.Text()
	return Credentials{
		User: user,
		Hash: passwordHash(password, salt),
		Salt: salt,
	}
}

// passwordHash uses MD5 because the Subsonic API prescribes it.
func passwordHash(password, salt string) string {
	sum := md5.Sum([]byte(password + salt))
	return hex.EncodeToString(sum[:])
}

// query returns the parameters that every API call carries.
func (c Credentials) query() url.Values {
	return url.Values{
		"u": {c.User},
		"t": {c.Hash},
		"s": {c.Salt},
		"v": {apiVersion},
		"c": {clientName},
		"f": {"json"},
	}
}
