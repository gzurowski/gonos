package main

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// newTestLogger returns a logger that writes debug lines without the time to buf.
func newTestLogger(buf *bytes.Buffer) *slog.Logger {
	return slog.New(slog.NewTextHandler(buf, &slog.HandlerOptions{
		Level: slog.LevelDebug,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if a.Key == slog.TimeKey && len(groups) == 0 {
				return slog.Attr{}
			}
			return a
		},
	}))
}

func TestLogRequests(t *testing.T) {
	// The bubble has a fake clock, so the duration is exact.
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		var buf bytes.Buffer
		h := logRequests(newTestLogger(&buf), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			time.Sleep(250 * time.Millisecond)
			w.WriteHeader(http.StatusUnauthorized)
		}))
		req := httptest.NewRequest(http.MethodGet, "/art/9xq2?linkCode=C", nil)
		req.Header.Set("Authorization", "Bearer s3cret")
		req.Header.Set("User-Agent", "Linux UPnP/1.0 Sonos/85.0-64200 (ZPS33)")
		req.Header.Set("X-Forwarded-For", "203.0.113.7")

		// Act
		h.ServeHTTP(httptest.NewRecorder(), req)

		// Assert: the query and the token are left out.
		want := `level=DEBUG msg=request method=GET path=/art/9xq2 status=401 duration=250ms remote=192.0.2.1:1234 ` +
			`forwarded_for=203.0.113.7 user_agent="Linux UPnP/1.0 Sonos/85.0-64200 (ZPS33)" ` +
			`authorization=true x_auth_token=false` + "\n"
		if got := buf.String(); got != want {
			t.Errorf("log line:\n got %s\nwant %s", got, want)
		}
	})
}

func TestLogRequestsStatus(t *testing.T) {
	tests := []struct {
		name    string
		handler http.HandlerFunc
		want    int
	}{
		{"nothing written", func(http.ResponseWriter, *http.Request) {}, http.StatusOK},
		{"body only", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("gonos")) }, http.StatusOK},
		{"header", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) }, http.StatusNotFound},
		{"header after body", func(w http.ResponseWriter, _ *http.Request) {
			w.Write([]byte("gonos"))
			w.WriteHeader(http.StatusInternalServerError)
		}, http.StatusOK},
		{"switching protocols", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusSwitchingProtocols) }, http.StatusSwitchingProtocols},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var buf bytes.Buffer
			h := logRequests(newTestLogger(&buf), tt.handler)
			rec := httptest.NewRecorder()

			// Act
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

			// Assert
			if rec.Code != tt.want {
				t.Errorf("status sent %d, want %d", rec.Code, tt.want)
			}
			if want := " status=" + strconv.Itoa(tt.want) + " "; !strings.Contains(buf.String(), want) {
				t.Errorf("log line = %s, want it to contain %q", buf.String(), want)
			}
		})
	}
}

func TestLogRequestsSkipsInformationalStatus(t *testing.T) {
	// Arrange: a real server, because ResponseRecorder takes a 1xx status as the final one.
	var buf bytes.Buffer
	srv := httptest.NewServer(logRequests(newTestLogger(&buf), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusEarlyHints)
		w.WriteHeader(http.StatusUnauthorized)
	})))
	defer srv.Close()

	// Act
	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	srv.Close() // waits for the handler, and with it for the log line

	// Assert
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("status sent %d, want %d", resp.StatusCode, http.StatusUnauthorized)
	}
	if want := " status=401 "; !strings.Contains(buf.String(), want) {
		t.Errorf("log line = %s, want it to contain %q", buf.String(), want)
	}
}

func TestLogRequestsCanFlush(t *testing.T) {
	// Arrange
	var buf bytes.Buffer
	var err error
	h := logRequests(newTestLogger(&buf), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		err = http.NewResponseController(w).Flush()
		w.WriteHeader(http.StatusInternalServerError) // too late: the flush has sent 200
	}))
	rec := httptest.NewRecorder()

	// Act
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	// Assert
	if err != nil || !rec.Flushed {
		t.Errorf("Flush: err = %v, flushed = %t; want it to reach the server's writer", err, rec.Flushed)
	}
	if want := " status=200 "; !strings.Contains(buf.String(), want) {
		t.Errorf("log line = %s, want it to contain %q", buf.String(), want)
	}
}

func TestClip(t *testing.T) {
	tests := []struct {
		name string
		s    string
		want string
	}{
		{"short", "Sonos", "Sonos"},
		{"at the limit", strings.Repeat("a", maxLogValue), strings.Repeat("a", maxLogValue)},
		{"too long", strings.Repeat("a", maxLogValue+1), strings.Repeat("a", maxLogValue) + "…"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := clip(tt.s)

			// Assert
			if got != tt.want {
				t.Errorf("clip = %q, want %q", got, tt.want)
			}
		})
	}
}
