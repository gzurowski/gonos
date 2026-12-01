package main

import (
	"log/slog"
	"net/http"
	"strings"
)

// authorize returns the credentials in token.
// Every route that needs a login calls it.
// Without a token it returns errLoginUnsupported.
// For a token that it cannot open it returns errLoginUnauthorized.
func (s *server) authorize(token string) (credentials, error) {
	if token == "" {
		return credentials{}, errLoginUnsupported
	}
	creds, err := s.tokens.open(token)
	if err != nil {
		slog.Warn("token rejected", "err", err) // log cause, but don't return
		return credentials{}, errLoginUnauthorized
	}
	return creds, nil
}

// bearerToken returns the token in the Authorization header.
// The Bearer prefix is optional.
func bearerToken(r *http.Request) string {
	return strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
}
