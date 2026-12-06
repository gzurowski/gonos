package main

import (
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// maxArtSize is the largest size in the image replacement rule of the Sonos portal.
const maxArtSize = 1500

// defaultArtSize is the size in the URL that artURI returns.
// The image replacement rule changes it to the size that a screen needs.
const defaultArtSize = 180

// artURI returns the albumArtURI for the cover image with the given ID, and nil without an ID.
// The URL holds no credential: the flag makes the Sonos app send the token in a header.
// The URL starts with the configured public URL, never with a value from a request.
func (s *server) artURI(coverArtID string) *albumArtURI {
	if coverArtID == "" {
		return nil
	}
	// The ID is escaped, so that it stays one element of the path.
	artURL := s.url.JoinPath("art", url.PathEscape(coverArtID), "size", strconv.Itoa(defaultArtSize))
	return &albumArtURI{URL: artURL.String(), RequiresAuthentication: true}
}

// handleArt answers GET and HEAD /art/{cover}/size/{size}, the URL in albumArtURI.
// It sends the cover image from Subsonic to the Sonos app.
// The app sends no credential, so the sealed cover in the URL holds the login and the cover art ID.
//
// See: https://docs.sonos.com/docs/add-album-art
func (s *server) handleArt(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "private")
	h.Set("Access-Control-Allow-Origin", "*")
	h.Set("Cross-Origin-Resource-Policy", "cross-origin")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")

	creds, coverArtID, err := s.art.open(r.PathValue("cover"))
	if err != nil {
		slog.Warn("sealed cover rejected", "err", err) // log cause, but don't return
		http.Error(w, http.StatusText(http.StatusNotFound), http.StatusNotFound)
		return
	}
	size, ok := artSize(r.PathValue("size"))
	if !ok {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}

	art, err := s.subsonic.coverArt(r.Context(), creds, coverArtID, size)
	if err != nil {
		slog.Warn("cover art failed", "err", err)
		status := subsonicErrorStatus(err)
		http.Error(w, http.StatusText(status), status)
		return
	}

	h.Set("Content-Type", art.contentType)
	h.Set("Content-Length", strconv.Itoa(len(art.data)))
	w.Write(art.data)
}

// artSize returns the image size in the last segment of an art URL.
// The Sonos app adds ".png" to the size, whatever the type of the image is.
func artSize(segment string) (int, bool) {
	size, err := strconv.Atoi(strings.TrimSuffix(segment, ".png"))
	if err != nil || size < 1 || size > maxArtSize {
		return 0, false
	}
	return size, true
}
