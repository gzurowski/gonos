package server

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/gzurowski/gonos/internal/subsonic"
)

// newTestLogger returns a logger that writes debug lines without the time and the duration to buf.
func newTestLogger(buf *bytes.Buffer) *slog.Logger {
	return slog.New(slog.NewTextHandler(buf, &slog.HandlerOptions{
		Level: slog.LevelDebug,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if (a.Key == slog.TimeKey || a.Key == "duration") && len(groups) == 0 {
				return slog.Attr{}
			}
			return a
		},
	}))
}

func TestLogRequests(t *testing.T) {
	// Arrange
	var buf bytes.Buffer
	h := logRequests(newTestLogger(&buf), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	req := httptest.NewRequest(http.MethodGet, "/art/"+storedSealedCover+"/size/180?linkCode=C", nil)
	req.Header.Set("Authorization", "Bearer s3cret")
	req.Header.Set("User-Agent", "Linux UPnP/1.0 Sonos/85.0-64200 (ZPS33)")
	req.Header.Set("X-Forwarded-For", "203.0.113.7")

	// Act
	h.ServeHTTP(httptest.NewRecorder(), req)

	// Assert: the sealed cover, the query and the token are left out.
	want := `level=DEBUG msg=request method=GET path=/art/.../size/180 status=401 remote=192.0.2.1:1234 ` +
		`forwarded_for=203.0.113.7 user_agent="Linux UPnP/1.0 Sonos/85.0-64200 (ZPS33)" ` +
		`authorization=true` + "\n"
	if got := buf.String(); got != want {
		t.Errorf("log line:\n got %s\nwant %s", got, want)
	}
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

func TestLogPath(t *testing.T) {
	tests := []struct {
		name string
		path string
		want string
	}{
		{"short elements", "/music/stream/tr-12", "/music/stream/tr-12"},
		{"at the limit", "/art/" + strings.Repeat("a", maxLogPathElement), "/art/" + strings.Repeat("a", maxLogPathElement)},
		{"too long", "/art/" + strings.Repeat("a", maxLogPathElement+1) + "/size/180", "/art/.../size/180"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := logPath(tt.path)

			// Assert
			if got != tt.want {
				t.Errorf("logPath = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLogPathHidesShortestSealedCover(t *testing.T) {
	// Arrange: no sealed cover is shorter than one of empty values
	sealedCover, err := newTestArtSealer(t, 1).seal(subsonic.Credentials{}, "")
	if err != nil {
		t.Fatal(err)
	}

	// Act
	got := logPath("/art/" + sealedCover + "/size/180")

	// Assert
	if want := "/art/.../size/180"; got != want {
		t.Errorf("logPath = %q, want %q", got, want)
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
		{"too long", strings.Repeat("a", maxLogValue+1), strings.Repeat("a", maxLogValue) + "..."},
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
