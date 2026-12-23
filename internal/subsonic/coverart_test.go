package subsonic

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestCoverArt(t *testing.T) {
	// Arrange
	var gotURL *url.URL
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotURL = r.URL
		w.Header().Set("Content-Type", "image/jpeg; name=cover.jpg")
		io.WriteString(w, "image")
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL)

	// Act
	got, err := c.CoverArt(t.Context(), testCreds, "al-2", 180)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if want := "/rest/getCoverArt"; gotURL.Path != want {
		t.Errorf("path = %q, want %q", gotURL.Path, want)
	}
	if want := "c=gonos&f=json&id=al-2&s=def&size=180&t=abc&u=bob&v=1.16.1"; gotURL.RawQuery != want {
		t.Errorf("query = %q, want %q", gotURL.RawQuery, want)
	}
	if want := "image/jpeg"; got.ContentType != want {
		t.Errorf("content type = %q, want %q", got.ContentType, want)
	}
	if want := "image"; string(got.Data) != want {
		t.Errorf("data = %q, want %q", got.Data, want)
	}
}

func TestCoverArtRejectsStatus(t *testing.T) {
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
				w.Header().Set("Content-Type", "image/jpeg")
				if r.URL.Path != "/rest/getCoverArt" {
					return
				}
				w.Header().Set("Location", "/elsewhere")
				w.WriteHeader(tt.status)
			}))
			defer srv.Close()
			c := newTestClient(t, srv.URL)

			// Act
			_, err := c.CoverArt(t.Context(), testCreds, "al-2", 180)

			// Assert
			if err == nil {
				t.Fatal("no error, want one")
			}
		})
	}
}

func TestCoverArtRejectsContent(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		body        string
		wantCode    int // 0 for errors without a Subsonic code
	}{
		{"error document", "application/json", `{"subsonic-response":{"status":"failed","version":"1.16.1","error":{"code":70,"message":"Cover not found"}}}`, 70},
		{"document without an error", "application/json", `{"subsonic-response":{"status":"ok","version":"1.16.1"}}`, 0},
		{"not an image", "text/html", "<html></html>", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", tt.contentType)
				io.WriteString(w, tt.body)
			}))
			defer srv.Close()
			c := newTestClient(t, srv.URL)

			// Act
			_, err := c.CoverArt(t.Context(), testCreds, "al-2", 180)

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

func TestCoverArtSizeLimit(t *testing.T) {
	tests := []struct {
		name    string
		size    int
		wantErr bool
	}{
		{"at the limit", maxCoverArtSize, false},
		{"over the limit", maxCoverArtSize + 1, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "image/jpeg")
				w.Write(make([]byte, tt.size))
			}))
			defer srv.Close()
			c := newTestClient(t, srv.URL)

			// Act
			got, err := c.CoverArt(t.Context(), testCreds, "al-2", 180)

			// Assert
			if gotErr := err != nil; gotErr != tt.wantErr {
				t.Fatalf("error = %v, want an error: %t", err, tt.wantErr)
			}
			if !tt.wantErr && len(got.Data) != tt.size {
				t.Errorf("%d bytes, want %d", len(got.Data), tt.size)
			}
		})
	}
}

func TestCoverArtErrorOmitsCredentials(t *testing.T) {
	// Arrange: a server that refuses the connection
	srv := httptest.NewServer(nil)
	srv.Close()
	c := newTestClient(t, srv.URL)
	creds := Credentials{User: "bob", Hash: "secret-hash", Salt: "secret-salt"}

	// Act
	_, err := c.CoverArt(t.Context(), creds, "al-2", 180)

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
