package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gzurowski/gonos/internal/subsonic"
)

var testCreds = subsonic.Credentials{User: "bob", Hash: "abc", Salt: "def"}

func testURL(t *testing.T, rawURL string) *url.URL {
	t.Helper()
	u, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func newTestSubsonicClient(t *testing.T, rawURL string) *subsonic.Client {
	t.Helper()
	return subsonic.NewClient(testURL(t, rawURL))
}

func assertSubsonicError(t *testing.T, err error, wantCode int) {
	t.Helper()
	if e, ok := errors.AsType[*subsonic.Error](err); !ok || e.Code != wantCode {
		t.Errorf("error = %v, want Subsonic error code %d", err, wantCode)
	}
}

// newTestServer returns a server with the public URL rawURL.
func newTestServer(t *testing.T, rawURL string) *server {
	t.Helper()
	return &server{url: testURL(t, rawURL)}
}

func TestRoutes(t *testing.T) {
	// Arrange
	h := new(server).routes()

	tests := []struct {
		name string
		path string
		want int
	}{
		{"root", "/", http.StatusOK},
		{"other path", "/nope", http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			// Act
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))

			// Assert
			if rec.Code != tt.want {
				t.Errorf("GET %s: status %d, want %d", tt.path, rec.Code, tt.want)
			}
		})
	}
}

func TestMount(t *testing.T) {
	tests := []struct {
		name string
		base string
		path string
		want int
	}{
		{"no base path", "", "/", http.StatusOK},
		{"below base path", "/music", "/music/", http.StatusOK},
		{"unknown path below base path", "/music", "/music/nope", http.StatusNotFound},
		{"outside base path", "/music", "/", http.StatusNotFound},
		{"other first segment", "/music", "/musical/", http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			h := mount(tt.base, new(server).routes())
			rec := httptest.NewRecorder()

			// Act
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))

			// Assert
			if rec.Code != tt.want {
				t.Errorf("GET %s: status %d, want %d", tt.path, rec.Code, tt.want)
			}
		})
	}
}

func TestMountRedirectStaysBelowBasePath(t *testing.T) {
	// Arrange
	h := mount("/music", new(server).routes())
	rec := httptest.NewRecorder()

	// Act
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/music", nil))

	// Assert
	if got, want := rec.Header().Get("Location"), "/music/"; got != want {
		t.Errorf("Location = %q, want %q", got, want)
	}
}

func TestHandlerClosesConnectionAfterLargeBody(t *testing.T) {
	// Arrange
	srv := httptest.NewServer(newTestServer(t, "https://gonos.example.com").handler())
	defer srv.Close()
	// Spaces, so that the SOAP decoder keeps reading until it hits the limit.
	body := strings.NewReader(strings.Repeat(" ", maxRequestSize+1))

	// Act
	resp, err := http.Post(srv.URL+"/ws/sonos", "text/xml", body)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	// Assert: the server stops at the limit, instead of reading the rest of the body.
	if !resp.Close {
		t.Error("connection kept open after a body over the limit, want it closed")
	}
}

func TestServeStopsOnCancel(t *testing.T) {
	// Arrange
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	errc := make(chan error, 1)
	go func() { errc <- serve(ctx, ln, new(server).routes()) }()

	resp, err := http.Get("http://" + ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	// Act
	cancel()

	// Assert
	if err := <-errc; err != nil {
		t.Errorf("serve after cancel: %v, want nil", err)
	}
}
