package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"testing"
)

func TestArtURI(t *testing.T) {
	tests := []struct {
		name       string
		url        string
		coverArtID string
		wantURL    string // with the sealed cover opened
	}{
		{"no base path", "https://gonos.example.com", "al-2", "https://gonos.example.com/art/sealed(bob,abc,def,al-2)/size/180"},
		{"base path", "https://gonos.example.com/music", "al-2", "https://gonos.example.com/music/art/sealed(bob,abc,def,al-2)/size/180"},
		{"ID that a URL must escape", "https://gonos.example.com", "a/b?c d", "https://gonos.example.com/art/sealed(bob,abc,def,a/b?c d)/size/180"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := newTestServer(t, tt.url)
			s.art = newTestArtSealer(t, 1)

			// Act
			got := s.artURI(testCreds, tt.coverArtID)

			// Assert: the sealed cover holds the login of the caller and the ID
			if got := openSealedCovers(t, s.art, got); got != tt.wantURL {
				t.Errorf("artURI(%q) = %q, want %q", tt.coverArtID, got, tt.wantURL)
			}
		})
	}
}

func TestHandleArt(t *testing.T) {
	tests := []struct {
		name     string
		target   string
		wantSize string // that Subsonic is asked for
	}{
		{"size alone", "/art/" + storedSealedCover + "/size/180", "180"},
		{"size with .png", "/art/" + storedSealedCover + "/size/600.png", "600"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var gotQuery url.Values
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotQuery = r.URL.Query()
				w.Header().Set("Content-Type", "image/jpeg")
				io.WriteString(w, "image")
			}))
			defer srv.Close()
			s := &server{subsonic: newTestSubsonicClient(t, srv.URL), art: newTestArtSealer(t, 1)}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, tt.target, nil)

			// Act
			s.routes().ServeHTTP(rec, req)

			// Assert: Subsonic is asked for the cover in the sealed cover, as the user in it
			if got, want := gotQuery.Get("id"), "al-2"; got != want {
				t.Errorf("Subsonic asked for the cover %q, want %q", got, want)
			}
			if got := gotQuery.Get("size"); got != tt.wantSize {
				t.Errorf("Subsonic asked for the size %q, want %q", got, tt.wantSize)
			}
			if got, want := gotQuery.Get("u"), "bob"; got != want {
				t.Errorf("Subsonic asked as %q, want %q", got, want)
			}
			// Assert: the app gets the image, with these headers only
			if rec.Code != http.StatusOK {
				t.Errorf("status %d, want %d", rec.Code, http.StatusOK)
			}
			wantHeader := http.Header{
				"Content-Type":                 {"image/jpeg"},
				"Content-Length":               {"5"},
				"Cache-Control":                {"private"},
				"Access-Control-Allow-Origin":  {"*"},
				"Cross-Origin-Resource-Policy": {"cross-origin"},
				"X-Content-Type-Options":       {"nosniff"},
				"Content-Security-Policy":      {"default-src 'none'; sandbox"},
			}
			if got := rec.Result().Header; !reflect.DeepEqual(got, wantHeader) {
				t.Errorf("header = %v, want %v", got, wantHeader)
			}
			if got, want := rec.Body.String(), "image"; got != want {
				t.Errorf("body = %q, want %q", got, want)
			}
		})
	}
}

func TestHandleArtRejectsSealedCover(t *testing.T) {
	tests := []struct {
		name  string
		cover string // the element of the URL after /art/
	}{
		{"a cover art ID", "al-2"},
		{"a token", storedToken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange: a server without a Subsonic client, so that a call to Subsonic fails the test
			s := &server{art: newTestArtSealer(t, 1)}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/art/"+tt.cover+"/size/180", nil)

			// Act
			s.routes().ServeHTTP(rec, req)

			// Assert
			if rec.Code != http.StatusNotFound {
				t.Errorf("status %d, want %d", rec.Code, http.StatusNotFound)
			}
			// Assert: an error has the headers for caches and for play.sonos.com too
			if got, want := rec.Header().Get("Cache-Control"), "private"; got != want {
				t.Errorf("Cache-Control = %q, want %q", got, want)
			}
			if got, want := rec.Header().Get("Access-Control-Allow-Origin"), "*"; got != want {
				t.Errorf("Access-Control-Allow-Origin = %q, want %q", got, want)
			}
		})
	}
}

func TestHandleArtRejectsSize(t *testing.T) {
	// Arrange: a server without a Subsonic client, so that a call to Subsonic fails the test
	s := &server{art: newTestArtSealer(t, 1)}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/art/"+storedSealedCover+"/size/0", nil)

	// Act
	s.routes().ServeHTTP(rec, req)

	// Assert
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestHandleArtSubsonicError(t *testing.T) {
	tests := []struct {
		name       string
		status     int // of the Subsonic answer
		body       string
		wantStatus int // that the app gets
	}{
		{"wrong credentials", http.StatusOK, `{"subsonic-response":{"status":"failed","version":"1.16.1","error":{"code":40,"message":"cause"}}}`, http.StatusUnauthorized},
		{"cover not found", http.StatusOK, `{"subsonic-response":{"status":"failed","version":"1.16.1","error":{"code":70,"message":"cause"}}}`, http.StatusNotFound},
		{"server failure", http.StatusInternalServerError, "cause", http.StatusBadGateway},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tt.status)
				io.WriteString(w, tt.body)
			}))
			defer srv.Close()
			s := &server{subsonic: newTestSubsonicClient(t, srv.URL), art: newTestArtSealer(t, 1)}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/art/"+storedSealedCover+"/size/180", nil)

			// Act
			s.routes().ServeHTTP(rec, req)

			// Assert: the app gets the status, but not the cause
			if rec.Code != tt.wantStatus {
				t.Errorf("status %d, want %d", rec.Code, tt.wantStatus)
			}
			// Cover URLs carry their own credentials.
			if got := rec.Header().Get("WWW-Authenticate"); got != "" {
				t.Errorf("WWW-Authenticate = %q, want no challenge", got)
			}
			if got, want := rec.Body.String(), http.StatusText(tt.wantStatus)+"\n"; got != want {
				t.Errorf("body = %q, want %q", got, want)
			}
		})
	}
}

func TestArtSize(t *testing.T) {
	tests := []struct {
		segment string
		want    int
		wantOK  bool
	}{
		{"180", 180, true},
		{"600.png", 600, true},
		{"1", 1, true},
		{"1500", 1500, true},
		{"0", 0, false},
		{"1501", 0, false},
		{"-1", 0, false},
		{"abc", 0, false},
		{"180.jpg", 0, false},
		{"", 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.segment, func(t *testing.T) {
			// Act
			got, ok := artSize(tt.segment)

			// Assert
			if got != tt.want || ok != tt.wantOK {
				t.Errorf("artSize(%q) = %d, %t, want %d, %t", tt.segment, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}
