package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gzurowski/gonos/internal/server"
	"github.com/gzurowski/gonos/internal/subsonic"
)

// Docker sends SIGKILL after 10 seconds, so shutdown has to finish sooner.
const shutdownGrace = 5 * time.Second

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)

	// After the first signal, stop catching signals, so that a second Ctrl+C ends Gonos at once.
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

	client := subsonic.NewClient(cfg.subsonicURL)
	handler, err := server.New(cfg.url, client, cfg.secret)
	if err != nil {
		return err
	}

	ln, err := net.Listen("tcp", cfg.addr)
	if err != nil {
		return err
	}
	slog.Info("listening", "addr", ln.Addr().String(), "url", cfg.url.String())

	return serve(ctx, ln, handler)
}

// serve answers requests on ln until ctx is cancelled.
func serve(ctx context.Context, ln net.Listener, h http.Handler) error {
	srv := &http.Server{
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       2 * time.Minute,
		// No WriteTimeout: it would cut off a stream, which can take as long as the song.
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
