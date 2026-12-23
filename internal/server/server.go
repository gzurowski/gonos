// Package server provides the HTTP handlers for Gonos.
package server

import (
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/gzurowski/gonos/internal/subsonic"
)

// maxRequestSize is the maximum size of a request body.
const maxRequestSize = 64 << 10 // 64 KiB

type server struct {
	started   time.Time
	url       *url.URL
	subsonic  *subsonic.Client
	tokens    *tokenSealer
	art       *artSealer
	linkCodes linkCodes
}

// New returns a handler that serves all routes below the path in publicURL.
func New(publicURL *url.URL, client *subsonic.Client, secret []byte) (http.Handler, error) {
	tokens, err := newTokenSealer(secret)
	if err != nil {
		return nil, fmt.Errorf("create token sealer: %w", err)
	}
	art, err := newArtSealer(secret)
	if err != nil {
		return nil, fmt.Errorf("create art sealer: %w", err)
	}
	s := &server{
		started:  time.Now(),
		url:      publicURL,
		subsonic: client,
		tokens:   tokens,
		art:      art,
	}
	return s.handler(), nil
}

// handler returns the handler for every request: the routes below the base path,
// with the request log and the body limit around them.
func (s *server) handler() http.Handler {
	h := logRequests(slog.Default(), mount(s.url.Path, s.routes()))
	// The body limit sits outside the log's writer, so that it reaches the server's own.
	// Only then does the server close the connection right after a body that is too large,
	// instead of reading up to 256 KiB more of it.
	return http.MaxBytesHandler(h, maxRequestSize)
}

// mount serves h below base, the path of the public URL.
func mount(base string, h http.Handler) http.Handler {
	if base == "" {
		return h
	}
	// A mux instead of a bare StripPrefix: it matches whole path segments
	// and redirects /music to /music/, not to /.
	mux := http.NewServeMux()
	mux.Handle(base+"/", http.StripPrefix(base, h))
	return mux
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintln(w, "gonos")
	})
	mux.HandleFunc("POST /ws/sonos", s.handleSOAP)
	mux.HandleFunc("GET /login", s.handleLoginPage)
	mux.HandleFunc("POST /login", s.handleLogin)
	mux.HandleFunc("GET /stream/{id}", s.handleStream)
	mux.HandleFunc("GET /art/{cover}/size/{size}", s.handleArt)
	mux.HandleFunc("POST /report/timePlayed", s.handleReport)

	return mux
}
