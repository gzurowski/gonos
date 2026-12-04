package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"testing"
)

func TestHandleStream(t *testing.T) {
	tests := []struct {
		name      string
		method    string
		target    string
		byteRange string // the Range header of the player
		status    int    // of the Subsonic answer
		wantID    string // the song that Subsonic is asked for
		wantBody  string
	}{
		{"whole song", http.MethodGet, "/stream/42", "", http.StatusOK, "42", "audio"},
		{"part of the song", http.MethodGet, "/stream/42", "bytes=0-", http.StatusPartialContent, "42", "audio"},
		{"range that the song does not have", http.MethodGet, "/stream/42", "bytes=9-", http.StatusRequestedRangeNotSatisfiable, "42", "audio"},
		{"ID that the URL escapes", http.MethodGet, "/stream/a%2Fb", "", http.StatusOK, "a/b", "audio"},
		// A HEAD request gets the headers of the song, but not the song.
		{"HEAD", http.MethodHead, "/stream/42", "", http.StatusOK, "42", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange: a Subsonic server that also sends a header that is not for the player
			var gotQuery url.Values
			var gotRange string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotQuery, gotRange = r.URL.Query(), r.Header.Get("Range")
				h := w.Header()
				h.Set("Content-Type", "audio/flac")
				h.Set("Content-Length", "5")
				h.Set("Content-Range", "bytes 0-4/5")
				h.Set("Accept-Ranges", "bytes")
				h.Set("Set-Cookie", "session=1")
				w.WriteHeader(tt.status)
				io.WriteString(w, "audio")
			}))
			defer srv.Close()
			s := &server{subsonic: newTestSubsonicClient(t, srv.URL), tokens: newTestTokenSealer(t, 1)}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(tt.method, tt.target, nil)
			req.Header.Set("Authorization", storedToken)
			if tt.byteRange != "" {
				req.Header.Set("Range", tt.byteRange)
			}

			// Act
			s.routes().ServeHTTP(rec, req)

			// Assert: Subsonic is asked as the user in the token
			if got := gotQuery.Get("id"); got != tt.wantID {
				t.Errorf("Subsonic asked for the song %q, want %q", got, tt.wantID)
			}
			if got, want := gotQuery.Get("u"), "bob"; got != want {
				t.Errorf("Subsonic asked as %q, want %q", got, want)
			}
			if gotRange != tt.byteRange {
				t.Errorf("Range sent to Subsonic = %q, want %q", gotRange, tt.byteRange)
			}
			// Assert: the player gets the answer of Subsonic, with these headers only
			if rec.Code != tt.status {
				t.Errorf("status %d, want %d", rec.Code, tt.status)
			}
			wantHeader := http.Header{
				"Content-Type":   {"audio/flac"},
				"Content-Length": {"5"},
				"Content-Range":  {"bytes 0-4/5"},
				"Accept-Ranges":  {"bytes"},
			}
			if got := rec.Result().Header; !reflect.DeepEqual(got, wantHeader) {
				t.Errorf("header = %v, want %v", got, wantHeader)
			}
			if got := rec.Body.String(); got != tt.wantBody {
				t.Errorf("body = %q, want %q", got, tt.wantBody)
			}
		})
	}
}

func TestHandleStreamRejectsToken(t *testing.T) {
	tests := []struct {
		name          string
		authorization string
	}{
		{"no token", ""},
		{"bad token", "not-a-token"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange: a server without a Subsonic client, so that a call to Subsonic fails the test
			s := &server{tokens: newTestTokenSealer(t, 1)}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/stream/42", nil)
			if tt.authorization != "" {
				req.Header.Set("Authorization", tt.authorization)
			}

			// Act
			s.routes().ServeHTTP(rec, req)

			// Assert
			if rec.Code != http.StatusUnauthorized {
				t.Errorf("status %d, want %d", rec.Code, http.StatusUnauthorized)
			}
			if got, want := rec.Header().Get("WWW-Authenticate"), "Bearer"; got != want {
				t.Errorf("WWW-Authenticate = %q, want %q", got, want)
			}
		})
	}
}

func TestHandleStreamSubsonicError(t *testing.T) {
	// Arrange: a Subsonic server that fails and names the cause
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "disk failure", http.StatusInternalServerError)
	}))
	defer srv.Close()
	s := &server{subsonic: newTestSubsonicClient(t, srv.URL), tokens: newTestTokenSealer(t, 1)}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/stream/42", nil)
	req.Header.Set("Authorization", storedToken)

	// Act
	s.routes().ServeHTTP(rec, req)

	// Assert: the player learns that the request failed, but not the cause
	if rec.Code != http.StatusBadGateway {
		t.Errorf("status %d, want %d", rec.Code, http.StatusBadGateway)
	}
	if got, want := rec.Body.String(), "Bad Gateway\n"; got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
}

func TestHandleStreamErrorDocument(t *testing.T) {
	tests := []struct {
		name          string
		code          int    // of the Subsonic error
		wantStatus    int    // that the player gets
		wantChallenge string // the WWW-Authenticate header
	}{
		{"song not found", 70, http.StatusNotFound, ""},
		{"wrong credentials", 40, http.StatusUnauthorized, "Bearer"},
		{"generic error", 0, http.StatusBadGateway, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange: a Subsonic server that reports an error with status 200
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprintf(w, `{"subsonic-response":{"status":"failed","version":"1.16.1","error":{"code":%d,"message":"cause"}}}`, tt.code)
			}))
			defer srv.Close()
			s := &server{subsonic: newTestSubsonicClient(t, srv.URL), tokens: newTestTokenSealer(t, 1)}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/stream/42", nil)
			req.Header.Set("Authorization", storedToken)

			// Act
			s.routes().ServeHTTP(rec, req)

			// Assert: the player gets the status, but not the document
			if rec.Code != tt.wantStatus {
				t.Errorf("status %d, want %d", rec.Code, tt.wantStatus)
			}
			if got := rec.Header().Get("WWW-Authenticate"); got != tt.wantChallenge {
				t.Errorf("WWW-Authenticate = %q, want %q", got, tt.wantChallenge)
			}
			if got, want := rec.Body.String(), http.StatusText(tt.wantStatus)+"\n"; got != want {
				t.Errorf("body = %q, want %q", got, want)
			}
		})
	}
}
