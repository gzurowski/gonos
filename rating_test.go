package main

import (
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/gzurowski/gonos/internal/smapi"
	"github.com/gzurowski/gonos/internal/subsonic"
)

func TestRateItem(t *testing.T) {
	tests := []struct {
		name     string
		rating   int
		wantPath string // the Subsonic call
	}{
		{"heart selected", 101, "/rest/star"},
		{"heart not selected", 100, "/rest/unstar"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var gotPath, gotID, gotUser string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath, gotID, gotUser = r.URL.Path, r.URL.Query().Get("id"), r.URL.Query().Get("u")
				io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1"}}`)
			}))
			defer srv.Close()
			s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

			// Act
			resp, err := s.rateItem(t.Context(), testCreds, "track:tr-7", tt.rating)
			if err != nil {
				t.Fatal(err)
			}
			got, err := xml.Marshal(resp)

			// Assert: Subsonic changes the star of the song in the ID, as the user in the token
			if err != nil {
				t.Fatal(err)
			}
			if gotPath != tt.wantPath {
				t.Errorf("path = %q, want %q", gotPath, tt.wantPath)
			}
			if gotID != "tr-7" {
				t.Errorf("song ID = %q, want %q", gotID, "tr-7")
			}
			if gotUser != "bob" {
				t.Errorf("user = %q, want %q", gotUser, "bob")
			}
			want := `<rateItemResponse xmlns="http://www.sonos.com/Services/1.1">` +
				`<rateItemResult><shouldSkip>false</shouldSkip></rateItemResult></rateItemResponse>`
			if string(got) != want {
				t.Errorf("response = %s, want %s", got, want)
			}
		})
	}
}

func TestRateItemRejectsID(t *testing.T) {
	tests := []struct {
		name string
		id   string
	}{
		{"no ID", ""},
		{"ID without a prefix", "tr-7"},
		{"not a track", "album:al-1"},
		{"track without an ID", "track:"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act: a server without a Subsonic client, so a call would fail the test
			_, err := (&server{}).rateItem(t.Context(), subsonic.Credentials{}, tt.id, 101)

			// Assert
			if !errors.Is(err, smapi.ErrItemNotFound) {
				t.Errorf("err = %v, want %v", err, smapi.ErrItemNotFound)
			}
		})
	}
}

func TestRateItemRejectsRating(t *testing.T) {
	tests := []struct {
		name   string
		rating int
	}{
		{"no rating", 0},
		{"below the two ratings", 99},
		{"above the two ratings", 102},
		{"negative", -101},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act: a server without a Subsonic client, so a call would fail the test
			_, err := (&server{}).rateItem(t.Context(), subsonic.Credentials{}, "track:tr-7", tt.rating)

			// Assert: Sonos gets the generic fault, and the log gets the cause
			if _, isFault := errors.AsType[*smapi.Fault](err); err == nil || isFault {
				t.Errorf("err = %v, want an error that is not a fault", err)
			}
		})
	}
}

func TestRateItemSubsonicError(t *testing.T) {
	// Arrange: the password changed after the login
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"failed","version":"1.16.1","error":{"code":40,"message":"Wrong username or password"}}}`)
	}))
	defer srv.Close()
	s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

	for _, rating := range []int{100, 101} {
		t.Run(strconv.Itoa(rating), func(t *testing.T) {
			// Act
			_, err := s.rateItem(t.Context(), testCreds, "track:tr-7", rating)

			// Assert: Sonos learns that the star did not change
			if !errors.Is(err, smapi.ErrLoginUnauthorized) {
				t.Errorf("err = %v, want %v", err, smapi.ErrLoginUnauthorized)
			}
		})
	}
}
