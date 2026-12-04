package main

import (
	"io"
	"log/slog"
	"net/http"
)

// streamHeaders are the headers of a Subsonic stream that the player gets.
var streamHeaders = []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges"}

// handleStream answers GET and HEAD /stream/{id}, the URL that getMediaURI hands out.
// It sends the song from Subsonic to the player.
func (s *server) handleStream(w http.ResponseWriter, r *http.Request) {
	creds, err := s.authorize(bearerToken(r))
	if err != nil {
		w.Header().Set("WWW-Authenticate", "Bearer")
		http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
		return
	}

	// The context of the request stops the call to Subsonic when the player goes away.
	resp, err := s.subsonic.stream(r.Context(), creds, r.PathValue("id"), r.Header.Get("Range"))
	if err != nil {
		slog.Warn("stream failed", "err", err)
		http.Error(w, http.StatusText(http.StatusBadGateway), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	for _, name := range streamHeaders {
		if v := resp.Header.Get(name); v != "" {
			w.Header().Set(name, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	if r.Method == http.MethodHead {
		return
	}
	// io.Copy moves the song in small pieces, so it is never in memory as a whole.
	if _, err := io.Copy(w, resp.Body); err != nil {
		// Not a warning: a player that skips a song closes the connection.
		slog.Debug("stream stopped", "err", err)
	}
}
