package subsonic

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"
)

func TestArtists(t *testing.T) {
	tests := []struct {
		name    string
		artists string // the result in the response
		want    []Artist
	}{
		{
			"two indexes",
			`{"ignoredArticles":"The","index":[` +
				`{"name":"C","artist":[{"id":"16","name":"The Clash","coverArt":"ar-16","albumCount":1},{"id":"27","name":"The Cure"}]},` +
				`{"name":"W","artist":[{"id":"13","name":"Wire"}]}]}`,
			[]Artist{{ID: "16", Name: "The Clash", CoverArt: "ar-16"}, {ID: "27", Name: "The Cure"}, {ID: "13", Name: "Wire"}},
		},
		{"empty library", `{"ignoredArticles":"The"}`, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var gotPath string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath = r.URL.Path
				io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","artists":`+tt.artists+`}}`)
			}))
			defer srv.Close()
			c := newTestClient(t, srv.URL)

			// Act
			got, err := c.Artists(t.Context(), testCreds)

			// Assert
			if err != nil {
				t.Fatal(err)
			}
			if want := "/rest/getArtists"; gotPath != want {
				t.Errorf("path = %q, want %q", gotPath, want)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("artists = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestArtistsError(t *testing.T) {
	// Arrange: the password changed after the login
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"failed","version":"1.16.1","error":{"code":40,"message":"Wrong username or password"}}}`)
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL)

	// Act
	got, err := c.Artists(t.Context(), testCreds)

	// Assert: the caller can still read the error code
	if e, ok := errors.AsType[*Error](err); !ok || e.Code != CodeWrongCredentials {
		t.Errorf("error = %v, want Subsonic error code %d", err, CodeWrongCredentials)
	}
	if got != nil {
		t.Errorf("artists = %v, want none", got)
	}
}

func TestArtist(t *testing.T) {
	// Arrange: an artist with an album, which has its own ID and name
	var got *url.URL
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","artist":{"id":"ar-1","name":"The Clash","albumCount":1,"album":[`+
			`{"id":"al-1","name":"Give 'Em Enough Rope"}]}}}`)
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL)

	// Act
	a, err := c.Artist(t.Context(), testCreds, "ar-1")

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if want := "/rest/getArtist"; got.Path != want {
		t.Errorf("path = %q, want %q", got.Path, want)
	}
	if id := got.Query().Get("id"); id != "ar-1" {
		t.Errorf("id = %q, want %q", id, "ar-1")
	}
	if want := (Artist{ID: "ar-1", Name: "The Clash"}); a != want {
		t.Errorf("artist = %+v, want %+v", a, want)
	}
}

func TestArtistRejectsEmptyResponse(t *testing.T) {
	// Arrange: an answer that is not an error and has no artist
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1"}}`)
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL)

	// Act
	_, err := c.Artist(t.Context(), testCreds, "ar-1")

	// Assert
	if err == nil {
		t.Error("err = nil, want an error")
	}
}

func TestArtistAlbums(t *testing.T) {
	// Arrange: an ID that would add a parameter if it were sent unescaped
	const artistID = "16&u=mallory"
	var got *url.URL
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","artist":{"id":"16","name":"The Clash","albumCount":2,"album":[`+
			`{"id":"al-2","name":"Give 'Em Enough Rope","artist":"The Clash","artistId":"16","coverArt":"al-2","year":1978},{"id":"al-1","name":"Sandinista!"}]}}}`)
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL)

	// Act
	albums, err := c.ArtistAlbums(t.Context(), testCreds, artistID)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if want := "/rest/getArtist"; got.Path != want {
		t.Errorf("path = %q, want %q", got.Path, want)
	}
	query := got.Query()
	if id := query.Get("id"); id != artistID {
		t.Errorf("id = %q, want %q", id, artistID)
	}
	if !slices.Equal(query["u"], []string{"bob"}) {
		t.Errorf("u = %q, want only %q", query["u"], "bob")
	}
	want := []Album{
		{ID: "al-2", Name: "Give 'Em Enough Rope", Artist: "The Clash", ArtistID: "16", CoverArt: "al-2", Year: 1978},
		{ID: "al-1", Name: "Sandinista!"},
	}
	if !slices.Equal(albums, want) {
		t.Errorf("albums = %+v, want %+v", albums, want)
	}
}
