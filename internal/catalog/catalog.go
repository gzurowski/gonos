// Package catalog maps the Subsonic music library to Sonos items.
package catalog

import "github.com/gzurowski/gonos/internal/subsonic"

// Catalog serves one user's library for an authenticated request.
type Catalog struct {
	client *subsonic.Client
	creds  subsonic.Credentials
	artURI func(subsonic.Credentials, string) string
}

// New returns a catalog for the user in creds.
// The server supplies artURI to build a cover URL or return "" for a missing cover.
func New(client *subsonic.Client, creds subsonic.Credentials, artURI func(subsonic.Credentials, string) string) *Catalog {
	return &Catalog{client: client, creds: creds, artURI: artURI}
}
