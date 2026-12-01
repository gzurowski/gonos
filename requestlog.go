package main

import (
	"cmp"
	"log/slog"
	"net/http"
)

// maxLogValue is the most bytes logged of a value that the caller chose.
// Without it, one line could be as long as the request header, 1 MiB by default.
const maxLogValue = 256

// logRequests writes one debug line per request to logger.
func logRequests(logger *slog.Logger, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sw := &statusWriter{ResponseWriter: w}
		h.ServeHTTP(sw, r)
		logger.Debug("request",
			"method", clip(r.Method),
			"path", clip(r.URL.Path),
			"status", cmp.Or(sw.status, http.StatusOK),
			"remote", r.RemoteAddr,
			"forwarded_for", clip(r.Header.Get("X-Forwarded-For")),
			"user_agent", clip(r.Header.Get("User-Agent")),
			"authorization", r.Header.Get("Authorization") != "",
			"x_auth_token", r.Header.Get("X-AuthToken") != "",
		)
	})
}

// clip shortens s to maxLogValue bytes and marks the cut.
func clip(s string) string {
	if len(s) > maxLogValue {
		return s[:maxLogValue] + "…"
	}
	return s
}

// statusWriter remembers the status code that a handler sends.
type statusWriter struct {
	http.ResponseWriter
	status int // 0 until the header is sent
}

func (w *statusWriter) WriteHeader(code int) {
	// The server ignores every header after the first, so the log does too.
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

// Write sends status 200 first, unless the handler has sent a header.
func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach the server's writer to flush or
// set deadlines. The embedded interface hides those methods.
func (w *statusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}
