package main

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
		wantURL    string
	}{
		{"no base path", "https://gonos.example.com", "al-2", "https://gonos.example.com/art/al-2/size/180"},
		{"base path", "https://gonos.example.com/music", "al-2", "https://gonos.example.com/music/art/al-2/size/180"},
		{"ID that a URL must escape", "https://gonos.example.com", "a/b?c d", "https://gonos.example.com/art/a%2Fb%3Fc%20d/size/180"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := newTestServer(t, tt.url)

			// Act
			got := s.artURI(tt.coverArtID)

			// Assert: the flag asks the app for the token, so the URL holds none
			want := albumArtURI{URL: tt.wantURL, RequiresAuthentication: true}
			if got == nil || *got != want {
				t.Errorf("artURI(%q) = %+v, want %+v", tt.coverArtID, got, want)
			}
		})
	}
}

func TestHandleArt(t *testing.T) {
	tests := []struct {
		name     string
		target   string
		wantID   string // the cover that Subsonic is asked for
		wantSize string
	}{
		{"size alone", "/art/al-2/size/180", "al-2", "180"},
		{"size with .png", "/art/al-2/size/600.png", "al-2", "600"},
		{"ID that the URL escapes", "/art/a%2Fb/size/180", "a/b", "180"},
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
			s := &server{subsonic: newTestSubsonicClient(t, srv.URL), tokens: newTestTokenSealer(t, 1)}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, tt.target, nil)
			req.Header.Set("X-AuthToken", storedToken)

			// Act
			s.routes().ServeHTTP(rec, req)

			// Assert: Subsonic is asked as the user in the token
			if got := gotQuery.Get("id"); got != tt.wantID {
				t.Errorf("Subsonic asked for the cover %q, want %q", got, tt.wantID)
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

func TestHandleArtRejectsToken(t *testing.T) {
	tests := []struct {
		name  string
		token string
	}{
		{"no token", ""},
		{"bad token", "not-a-token"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange: a server without a Subsonic client, so that a call to Subsonic fails the test
			s := &server{tokens: newTestTokenSealer(t, 1)}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/art/al-2/size/180", nil)
			if tt.token != "" {
				req.Header.Set("X-AuthToken", tt.token)
			}

			// Act
			s.routes().ServeHTTP(rec, req)

			// Assert
			if rec.Code != http.StatusUnauthorized {
				t.Errorf("status %d, want %d", rec.Code, http.StatusUnauthorized)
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
	s := &server{tokens: newTestTokenSealer(t, 1)}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/art/al-2/size/0", nil)
	req.Header.Set("X-AuthToken", storedToken)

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
			s := &server{subsonic: newTestSubsonicClient(t, srv.URL), tokens: newTestTokenSealer(t, 1)}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/art/al-2/size/180", nil)
			req.Header.Set("X-AuthToken", storedToken)

			// Act
			s.routes().ServeHTTP(rec, req)

			// Assert: the app gets the status, but not the cause
			if rec.Code != tt.wantStatus {
				t.Errorf("status %d, want %d", rec.Code, tt.wantStatus)
			}
			if got, want := rec.Body.String(), http.StatusText(tt.wantStatus)+"\n"; got != want {
				t.Errorf("body = %q, want %q", got, want)
			}
		})
	}
}

func TestHandleArtPreflight(t *testing.T) {
	// Arrange: a server without a token sealer, because a preflight has no token
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodOptions, "/art/al-2/size/600.png", nil)

	// Act
	new(server).routes().ServeHTTP(rec, req)

	// Assert
	if rec.Code != http.StatusNoContent {
		t.Errorf("status %d, want %d", rec.Code, http.StatusNoContent)
	}
	wantHeader := http.Header{
		"Access-Control-Allow-Origin":  {"*"},
		"Access-Control-Allow-Headers": {"X-AuthToken, X-AuthKey, X-HouseHoldId"},
		"Access-Control-Max-Age":       {"86400"},
	}
	if got := rec.Result().Header; !reflect.DeepEqual(got, wantHeader) {
		t.Errorf("header = %v, want %v", got, wantHeader)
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
