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

// If authorizeHTTP returns false, it has already sent the 401 response.
func (s *server) authorizeHTTP(w http.ResponseWriter, r *http.Request) (subsonic.Credentials, bool) {
	creds, err := s.authorize(bearerToken(r))
	if err != nil {
		writeUnauthorized(w)
		return subsonic.Credentials{}, false
	}
	return creds, true
}

func writeUnauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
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
