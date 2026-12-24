package subsonic

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

var testCreds = Credentials{User: "bob", Hash: "abc", Salt: "def"}

// newTestClient returns a client for the server at rawURL.
func newTestClient(t *testing.T, rawURL string) *Client {
	t.Helper()
	base, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	return NewClient(base)
}

func TestNewClientWithTransport(t *testing.T) {
	// Arrange
	transport := &http.Transport{ResponseHeaderTimeout: time.Second}

	// Act
	NewClientWithTransport(&url.URL{}, transport)

	// Assert: other clients can still use the original timeout.
	if got := transport.ResponseHeaderTimeout; got != time.Second {
		t.Errorf("original transport timeout = %v, want %v", got, time.Second)
	}
}

func TestPing(t *testing.T) {
	tests := []struct {
		name     string
		basePath string
		wantPath string
	}{
		{"no base path", "", "/rest/ping"},
		{"base path", "/music", "/music/rest/ping"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var got *url.URL
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got = r.URL
				io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1"}}`)
			}))
			defer srv.Close()
			c := newTestClient(t, srv.URL+tt.basePath)

			// Act
			err := c.Ping(t.Context(), testCreds)

			// Assert
			if err != nil {
				t.Fatal(err)
			}
			if got.Path != tt.wantPath {
				t.Errorf("path = %q, want %q", got.Path, tt.wantPath)
			}
			if want := "c=gonos&f=json&s=def&t=abc&u=bob&v=1.16.1"; got.RawQuery != want {
				t.Errorf("query = %q, want %q", got.RawQuery, want)
			}
		})
	}
}

func TestPingRejects(t *testing.T) {
	tests := []struct {
		name     string
		status   int
		body     string
		wantCode int // 0 for errors without a Subsonic code
	}{
		{"wrong password", http.StatusOK, `{"subsonic-response":{"status":"failed","version":"1.16.1","error":{"code":40,"message":"Wrong username or password"}}}`, 40},
		{"HTTP error", http.StatusBadGateway, `{"subsonic-response":{"status":"ok"}}`, 0},
		{"not JSON", http.StatusOK, "<html>", 0},
		{"no status", http.StatusOK, `{}`, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				io.WriteString(w, tt.body)
			}))
			defer srv.Close()
			c := newTestClient(t, srv.URL)

			// Act
			err := c.Ping(t.Context(), testCreds)

			// Assert
			if err == nil {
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

func TestGetKeepsLogin(t *testing.T) {
	// Arrange
	var got url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Query()
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1"}}`)
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL)

	// Act: a parameter with the name of a login parameter
	_, err := c.get(t.Context(), testCreds, "ping", url.Values{"u": {"mallory"}})

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got["u"], []string{"bob"}) {
		t.Errorf("u = %q, want only %q", got["u"], "bob")
	}
}

func TestPingErrorOmitsCredentials(t *testing.T) {
	// Arrange: a server that refuses the connection
	srv := httptest.NewServer(nil)
	srv.Close()
	c := newTestClient(t, srv.URL)
	creds := Credentials{User: "bob", Hash: "secret-hash", Salt: "secret-salt"}

	// Act
	err := c.Ping(t.Context(), creds)

	// Assert
	if err == nil {
		t.Fatal("no error, want one")
	}
	for _, secret := range []string{creds.Hash, creds.Salt} {
		if strings.Contains(err.Error(), secret) {
			t.Errorf("error %q contains %q", err, secret)
		}
	}
}
