package subsonic

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestStream(t *testing.T) {
	tests := []struct {
		name      string
		byteRange string
		wantRange []string // the Range headers that the server gets
		status    int
	}{
		{"whole song", "", nil, http.StatusOK},
		{"part of the song", "bytes=2-", []string{"bytes=2-"}, http.StatusPartialContent},
		{"range that the song does not have", "bytes=9-", []string{"bytes=9-"}, http.StatusRequestedRangeNotSatisfiable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var gotURL *url.URL
			var gotHeader http.Header
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotURL, gotHeader = r.URL, r.Header
				w.Header().Set("Content-Type", "audio/flac")
				w.WriteHeader(tt.status)
				io.WriteString(w, "audio")
			}))
			defer srv.Close()
			c := newTestClient(t, srv.URL)

			// Act
			resp, err := c.Stream(t.Context(), testCreds, "tr-7", tt.byteRange)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			body, err := io.ReadAll(resp.Body)

			// Assert
			if err != nil {
				t.Fatal(err)
			}
			if want := "/rest/stream"; gotURL.Path != want {
				t.Errorf("path = %q, want %q", gotURL.Path, want)
			}
			if want := "c=gonos&f=json&id=tr-7&s=def&t=abc&u=bob&v=1.16.1"; gotURL.RawQuery != want {
				t.Errorf("query = %q, want %q", gotURL.RawQuery, want)
			}
			if got, want := gotHeader.Get("Accept-Encoding"), "identity"; got != want {
				t.Errorf("Accept-Encoding = %q, want %q", got, want)
			}
			if got := gotHeader["Range"]; !slices.Equal(got, tt.wantRange) {
				t.Errorf("Range = %q, want %q", got, tt.wantRange)
			}
			if resp.StatusCode != tt.status {
				t.Errorf("status %d, want %d", resp.StatusCode, tt.status)
			}
			if got, want := resp.Header.Get("Content-Type"), "audio/flac"; got != want {
				t.Errorf("Content-Type = %q, want %q", got, want)
			}
			if got, want := string(body), "audio"; got != want {
				t.Errorf("body = %q, want %q", got, want)
			}
		})
	}
}

// Keep the client's timeouts, but dial the in-memory server so synctest can advance the clock.
func newStreamTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewTestServer(t, handler)
	dial := srv.Client().Transport.(*http.Transport).DialContext
	c := newTestClient(t, srv.URL)
	transport := c.httpClient.Transport.(*http.Transport)
	transport.Proxy = nil
	transport.DialContext = dial
	return c
}

func TestStreamHeaderTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		c := newStreamTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
			case <-time.After(2 * RequestTimeout):
				w.WriteHeader(http.StatusOK)
			}
		})

		// Act
		start := time.Now()
		resp, err := c.Stream(t.Context(), testCreds, "tr-7", "")

		// Assert
		if err == nil {
			resp.Body.Close()
			t.Fatal("no error, want a timeout waiting for headers")
		}
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("error = %v, want deadline exceeded", err)
		}
		if elapsed := time.Since(start); elapsed != RequestTimeout {
			t.Errorf("elapsed = %v, want %v", elapsed, RequestTimeout)
		}
	})
}

func TestStreamPlaysPastTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		c := newStreamTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "audio/flac")
			w.(http.Flusher).Flush()
			time.Sleep(2 * RequestTimeout)
			io.WriteString(w, "audio")
		})

		// Act
		resp, err := c.Stream(t.Context(), testCreds, "tr-7", "")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)

		// Assert
		if err != nil {
			t.Fatal(err)
		}
		if string(body) != "audio" {
			t.Errorf("body = %q, want audio", body)
		}
	})
}

func TestStreamRejectsStatus(t *testing.T) {
	tests := []struct {
		name   string
		status int
	}{
		// The other path of the fake server answers with status 200, so a followed redirect shows.
		{"redirect", http.StatusFound},
		{"not found", http.StatusNotFound},
		{"server error", http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/rest/stream" {
					return
				}
				w.Header().Set("Location", "/elsewhere")
				w.WriteHeader(tt.status)
			}))
			defer srv.Close()
			c := newTestClient(t, srv.URL)

			// Act
			resp, err := c.Stream(t.Context(), testCreds, "tr-7", "")

			// Assert
			if err == nil {
				resp.Body.Close()
				t.Fatalf("status %d and no error, want an error", resp.StatusCode)
			}
		})
	}
}

func TestStreamRejectsDocument(t *testing.T) {
	const notFound = `{"subsonic-response":{"status":"failed","version":"1.16.1","error":{"code":70,"message":"Song not found"}}}`
	tests := []struct {
		name        string
		contentType string
		body        string
		wantCode    int // 0 for errors without a Subsonic code
	}{
		{"error", "application/json", notFound, 70},
		{"content type with a parameter", "application/json; charset=utf-8", notFound, 70},
		{"malformed JSON", "application/json", "{", 0},
		{"no error", "application/json", `{"subsonic-response":{"status":"ok","version":"1.16.1"}}`, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange: a server that sends a document with status 200, as Gonic and Navidrome do
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", tt.contentType)
				io.WriteString(w, tt.body)
			}))
			defer srv.Close()
			c := newTestClient(t, srv.URL)

			// Act
			resp, err := c.Stream(t.Context(), testCreds, "tr-7", "")

			// Assert
			if err == nil {
				resp.Body.Close()
				t.Fatal("no error, want one")
			}
			var code int
			if e, ok := errors.AsType[*Error](err); ok {
				code = e.Code
			}
			if code != tt.wantCode {
				t.Errorf("error = %v, want Subsonic error code %d", err, tt.wantCode)
			}
		})
	}
}

func TestStreamErrorOmitsCredentials(t *testing.T) {
	// Arrange: a server that refuses the connection
	srv := httptest.NewServer(nil)
	srv.Close()
	c := newTestClient(t, srv.URL)
	creds := Credentials{User: "bob", Hash: "secret-hash", Salt: "secret-salt"}

	// Act
	resp, err := c.Stream(t.Context(), creds, "tr-7", "")

	// Assert
	if err == nil {
		resp.Body.Close()
		t.Fatal("no error, want one")
	}
	for _, secret := range []string{creds.Hash, creds.Salt} {
		if strings.Contains(err.Error(), secret) {
			t.Errorf("error %q contains %q", err, secret)
		}
	}
}

func TestNowPlaying(t *testing.T) {
	// Arrange
	var got *url.URL
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1"}}`)
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL)

	// Act
	err := c.NowPlaying(t.Context(), testCreds, "tr-7")

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if want := "/rest/scrobble"; got.Path != want {
		t.Errorf("path = %q, want %q", got.Path, want)
	}
	if want := "c=gonos&f=json&id=tr-7&s=def&submission=false&t=abc&u=bob&v=1.16.1"; got.RawQuery != want {
		t.Errorf("query = %q, want %q", got.RawQuery, want)
	}
}

func TestScrobble(t *testing.T) {
	// Arrange
	var got *url.URL
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1"}}`)
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL)
	playedAt := time.Date(2026, 12, 23, 12, 0, 0, 250_000_000, time.UTC)

	// Act
	err := c.Scrobble(t.Context(), testCreds, "tr-7", playedAt)

	// Assert: a finished play, with its start in milliseconds since 1970
	if err != nil {
		t.Fatal(err)
	}
	if want := "/rest/scrobble"; got.Path != want {
		t.Errorf("path = %q, want %q", got.Path, want)
	}
	if want := "c=gonos&f=json&id=tr-7&s=def&submission=true&t=abc&time=1798027200250&u=bob&v=1.16.1"; got.RawQuery != want {
		t.Errorf("query = %q, want %q", got.RawQuery, want)
	}
}
