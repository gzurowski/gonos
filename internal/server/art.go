package server

import (
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gzurowski/gonos/internal/subsonic"
)

// maxArtSize is the largest size in the image replacement rule of the Sonos portal.
const maxArtSize = 1500

// defaultArtSize is the size in the URL that artURI returns.
// The image replacement rule changes it to the size that a screen needs.
const defaultArtSize = 180

// artURI returns the URL of the cover image with the given ID, and "" without an ID.
// The Sonos app sends no credential for a cover, so the URL holds a sealed cover: creds and the ID, encrypted.
// The URL starts with the configured public URL, never with a value from a request.
func (s *server) artURI(creds subsonic.Credentials, coverArtID string) string {
	if coverArtID == "" {
		return ""
	}
	sealedCover, err := s.art.seal(creds, coverArtID)
	if err != nil {
		// A cover is optional, so the item goes out without one.
		slog.Warn("seal cover failed", "err", err)
		return ""
	}
	return s.url.JoinPath("art", sealedCover, "size", strconv.Itoa(defaultArtSize)).String()
}

// handleArt answers GET and HEAD /art/{cover}/size/{size}, the URL in albumArtURI.
// It sends the cover image from Subsonic to the Sonos app.
// The app sends no credential, so the sealed cover in the URL holds the login and the cover art ID.
//
// See: https://docs.sonos.com/docs/add-album-art
func (s *server) handleArt(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	// A shared cache must not keep a cover: its copy would still answer after a password change.
	// Without this header, Cloudflare caches URLs that end in .png.
	h.Set("Cache-Control", "private")
	// play.sonos.com loads covers in the browser, so from another origin.
	h.Set("Access-Control-Allow-Origin", "*")
	h.Set("Cross-Origin-Resource-Policy", "cross-origin")
	// The image comes from Subsonic unchanged. It can be an SVG with a script, which must not run.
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

	art, err := s.subsonic.CoverArt(r.Context(), creds, coverArtID, size)
	if err != nil {
		slog.Warn("cover art failed", "err", err)
		status, _ := mapSubsonicError(err)
		http.Error(w, http.StatusText(status), status)
		return
	}

	h.Set("Content-Type", art.ContentType)
	h.Set("Content-Length", strconv.Itoa(len(art.Data)))
	w.Write(art.Data)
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
