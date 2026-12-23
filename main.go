package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gzurowski/gonos/internal/subsonic"
)

// Docker sends SIGKILL after 10 seconds, so shutdown has to finish sooner.
const shutdownGrace = 5 * time.Second

// maxRequestSize is the maximum size of a request body.
const maxRequestSize = 64 << 10 // 64 KiB

// server represents the HTTP server.
type server struct {
	started   time.Time
	url       *url.URL
	subsonic  *subsonic.Client
	tokens    *tokenSealer
	art       *artSealer
	linkCodes linkCodes
}

// newServer returns a server for the given configuration.
func newServer(cfg config) (*server, error) {
	tokens, err := newTokenSealer(cfg.secret)
	if err != nil {
		return nil, fmt.Errorf("create token sealer: %w", err)
	}
	art, err := newArtSealer(cfg.secret)
	if err != nil {
		return nil, fmt.Errorf("create art sealer: %w", err)
	}
	return &server{
		started:  time.Now(),
		url:      cfg.url,
		subsonic: subsonic.NewClient(cfg.subsonicURL),
		tokens:   tokens,
		art:      art,
	}, nil
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)

	context.AfterFunc(ctx, stop)

	if err := run(ctx, os.Getenv); err != nil {
		slog.Error("Gonos stopped", "err", err)
		os.Exit(1)
	}
}

// run is main without os.Exit
func run(ctx context.Context, getenv func(string) string) error {
	var level slog.LevelVar
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: &level})))

	cfg, err := loadConfig(getenv)
	if err != nil {
		return err
	}
	level.Set(cfg.logLevel)

	s, err := newServer(cfg)
	if err != nil {
		return err
	}

	ln, err := net.Listen("tcp", cfg.addr)
	if err != nil {
		return err
	}
	slog.Info("listening", "addr", ln.Addr().String(), "url", cfg.url.String())

	return serve(ctx, ln, s.handler())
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

// serve answers requests on ln until ctx is cancelled.
func serve(ctx context.Context, ln net.Listener, h http.Handler) error {
	srv := &http.Server{
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}

	slog.Info("shutting down")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownGrace)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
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
	// root path handler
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
