package main

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// newTestSubsonicClient returns a client for the server at rawURL.
func newTestSubsonicClient(t *testing.T, rawURL string) *subsonicClient {
	t.Helper()
	base, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	return newSubsonicClient(base)
}

func TestPasswordHash(t *testing.T) {
	// Act: the example from the OpenSubsonic API reference
	got := passwordHash("sesame", "c19b2d")

	// Assert
	if want := "26719a1196d2a940705a59634eb18eab"; got != want {
		t.Errorf("hash = %q, want %q", got, want)
	}
}

func TestNewCredentials(t *testing.T) {
	// Act
	a := newCredentials("bob", "sesame")
	b := newCredentials("bob", "sesame")

	// Assert
	if a.user != "bob" {
		t.Errorf("user = %q, want %q", a.user, "bob")
	}
	if want := passwordHash("sesame", a.salt); a.hash != want {
		t.Errorf("hash = %q, want %q", a.hash, want)
	}
	if a.salt == b.salt {
		t.Errorf("salt %q used twice, want a new one each time", a.salt)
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
			c := newTestSubsonicClient(t, srv.URL+tt.basePath)

			// Act
			err := c.ping(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"})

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
		wantCode int // of a subsonicError; 0 for any other error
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
			c := newTestSubsonicClient(t, srv.URL)

			// Act
			err := c.ping(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"})

			// Assert
			if err == nil {
				t.Fatal("no error, want one")
			}
			var code int
			if e, ok := errors.AsType[*subsonicError](err); ok {
				code = e.Code
			}
			if code != tt.wantCode {
				t.Errorf("error = %v, want Subsonic error code %d", err, tt.wantCode)
			}
		})
	}
}

func TestPingErrorOmitsCredentials(t *testing.T) {
	// Arrange: a server that refuses the connection
	srv := httptest.NewServer(nil)
	srv.Close()
	c := newTestSubsonicClient(t, srv.URL)
	creds := credentials{user: "bob", hash: "secret-hash", salt: "secret-salt"}

	// Act
	err := c.ping(t.Context(), creds)

	// Assert
	if err == nil {
		t.Fatal("no error, want one")
	}
	for _, secret := range []string{creds.hash, creds.salt} {
		if strings.Contains(err.Error(), secret) {
			t.Errorf("error %q contains %q", err, secret)
		}
	}
}
