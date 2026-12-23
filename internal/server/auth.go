package server

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/gzurowski/gonos/internal/smapi"
	"github.com/gzurowski/gonos/internal/subsonic"
)

// authorize returns the credentials in token.
// Every route that needs a login calls it.
// Without a token it returns smapi.ErrLoginUnsupported.
// For a token that it cannot open it returns smapi.ErrLoginUnauthorized.
func (s *server) authorize(token string) (subsonic.Credentials, error) {
	if token == "" {
		return subsonic.Credentials{}, smapi.ErrLoginUnsupported
	}
	creds, err := s.tokens.open(token)
	if err != nil {
		slog.Warn("token rejected", "err", err) // log cause, but don't return
		return subsonic.Credentials{}, smapi.ErrLoginUnauthorized
	}
	return creds, nil
}

// bearerToken returns the token in the Authorization header.
// The Bearer scheme is optional.
func bearerToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	scheme, token, ok := strings.Cut(h, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return h // a bare token
	}
	return strings.TrimLeft(token, " ")
}
