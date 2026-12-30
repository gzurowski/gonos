package subsonic

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"
)

func TestPlaylists(t *testing.T) {
	tests := []struct {
		name      string
		playlists string // the result in the response
		want      []Playlist
	}{
		{
			"two playlists",
			`{"playlist":[{"id":"pl-1","name":"Road Trip","comment":"","owner":"bob","songCount":2,"duration":318,"coverArt":"pl-1"},` +
				`{"id":"pl-2","name":"Rock & Roll","owner":"alice","songCount":0,"duration":0,"public":true}]}`,
			[]Playlist{{ID: "pl-1", Name: "Road Trip", CoverArt: "pl-1"}, {ID: "pl-2", Name: "Rock & Roll"}},
		},
		{"no playlists", `{"playlist":[]}`, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var gotPath string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath = r.URL.Path
				io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","playlists":`+tt.playlists+`}}`)
			}))
			defer srv.Close()
			c := newTestClient(t, srv.URL)

			// Act
			got, err := c.Playlists(t.Context(), testCreds)

			// Assert
			if err != nil {
				t.Fatal(err)
			}
			if want := "/rest/getPlaylists"; gotPath != want {
				t.Errorf("path = %q, want %q", gotPath, want)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("playlists = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPlaylistSongs(t *testing.T) {
	// Arrange
	var got *url.URL
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","playlist":{"id":"pl-1","name":"Road Trip","songCount":2,"entry":[`+
			`{"id":"tr-2","title":"English Civil War","isDir":false,"album":"Give 'Em Enough Rope","artist":"The Clash","track":2,"duration":215,"suffix":"flac","contentType":"audio/flac"},`+
			`{"id":"tr-7","title":"A Forest"}]}}}`)
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL)

	// Act
	songs, err := c.PlaylistSongs(t.Context(), testCreds, "pl-1")

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if want := "/rest/getPlaylist"; got.Path != want {
		t.Errorf("path = %q, want %q", got.Path, want)
	}
	if id := got.Query().Get("id"); id != "pl-1" {
		t.Errorf("id = %q, want %q", id, "pl-1")
	}
	want := []Song{
		{ID: "tr-2", Title: "English Civil War", Artist: "The Clash", Album: "Give 'Em Enough Rope", Track: 2, Duration: 215, ContentType: "audio/flac"},
		{ID: "tr-7", Title: "A Forest"},
	}
	if !slices.Equal(songs, want) {
		t.Errorf("songs = %+v, want %+v", songs, want)
	}
}
