package server

import (
	"cmp"
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// maxLogValue is the most bytes logged of a value that the caller chose.
// Without it, one line could be as long as the request header, 1 MiB by default.
const maxLogValue = 256

// maxLogPathElement is the most bytes logged of one element of the path.
// A sealed cover is longer, at least 76 characters, and it holds a login.
const maxLogPathElement = 64

// logRequests writes one debug line per request to logger.
// Handlers add to the line with addToRequestLine.
func logRequests(logger *slog.Logger, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w}
		line := new(requestLine)
		h.ServeHTTP(sw, r.WithContext(context.WithValue(r.Context(), requestLineKey{}, line)))
		attrs := []slog.Attr{
			slog.String("method", clip(r.Method)),
			slog.String("path", clip(logPath(r.URL.Path))),
			slog.Int("status", cmp.Or(sw.status, http.StatusOK)),
			slog.Duration("duration", time.Since(start).Round(time.Microsecond)),
			slog.String("remote", r.RemoteAddr),
			slog.String("forwarded_for", clip(r.Header.Get("X-Forwarded-For"))),
			slog.String("user_agent", clip(r.Header.Get("User-Agent"))),
			slog.Bool("authorization", r.Header.Get("Authorization") != ""),
		}
		logger.LogAttrs(r.Context(), slog.LevelDebug, "request", append(attrs, line.attrs...)...)
	})
}

// requestLine holds what handlers add to the log line of a request.
type requestLine struct {
	attrs []slog.Attr
}

// requestLineKey is the context key for the *requestLine of a request.
type requestLineKey struct{}

// addToRequestLine adds attrs to the log line of r.
// It does nothing for a request that has not passed through logRequests.
func addToRequestLine(r *http.Request, attrs ...slog.Attr) {
	line, ok := r.Context().Value(requestLineKey{}).(*requestLine)
	if !ok {
		return
	}
	line.attrs = append(line.attrs, attrs...)
}

// logPath returns path with "..." in place of each element longer than maxLogPathElement.
// The rule goes by the length, so it holds for each route, each method and each base path.
func logPath(path string) string {
	var b strings.Builder
	sep := ""
	// SplitSeq makes no slice of the elements, which a path of 1 MiB could fill with a million entries.
	for elem := range strings.SplitSeq(path, "/") {
		if len(elem) > maxLogPathElement {
			elem = "..."
		}
		b.WriteString(sep)
		b.WriteString(elem)
		sep = "/"
	}
	return b.String()
}

// clip shortens s to maxLogValue bytes and marks the cut.
func clip(s string) string {
	if len(s) > maxLogValue {
		return s[:maxLogValue] + "..."
	}
	return s
}

// statusWriter remembers the status code that a handler sends.
type statusWriter struct {
	http.ResponseWriter
	status int // 0 until the final header is sent
}

func (w *statusWriter) WriteHeader(code int) {
	// The server keeps the first final status and ignores later ones, so the log does too.
	// Informational ones (1xx) can come before it, but 101 Switching Protocols is final.
	if w.status == 0 && (code >= 200 || code == http.StatusSwitchingProtocols) {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

// Write sends status 200 first, unless the handler has sent a final status.
func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

// FlushError sends status 200 first, unless the handler has sent a final status.
// http.ResponseController calls it in place of Unwrap, so the flush cannot bypass the log.
func (w *statusWriter) FlushError() error {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return http.NewResponseController(w.ResponseWriter).Flush()
}

// Unwrap lets http.ResponseController reach the server's writer to set
// deadlines. The embedded interface hides those methods.
func (w *statusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}
