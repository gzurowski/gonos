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

func TestSearchArtists(t *testing.T) {
	// Arrange: a query that would add a parameter if it were sent unescaped
	const query = "cla&u=mallory"
	var got *url.URL
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","searchResult3":{"artist":[`+
			`{"id":"ar-1","name":"The Clash","coverArt":"ar-1","albumCount":2},{"id":"ar-2","name":"Clannad"}]}}}`)
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL)

	// Act
	artists, err := c.SearchArtists(t.Context(), testCreds, query, 2)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if want := "/rest/search3"; got.Path != want {
		t.Errorf("path = %q, want %q", got.Path, want)
	}
	if want := "albumCount=0&artistCount=2&c=gonos&f=json&query=cla%26u%3Dmallory&s=def&songCount=0&t=abc&u=bob&v=1.16.1"; got.RawQuery != want {
		t.Errorf("query = %q, want %q", got.RawQuery, want)
	}
	want := []Artist{{ID: "ar-1", Name: "The Clash", CoverArt: "ar-1"}, {ID: "ar-2", Name: "Clannad"}}
	if !slices.Equal(artists, want) {
		t.Errorf("artists = %+v, want %+v", artists, want)
	}
}

func TestSearchAlbums(t *testing.T) {
	// Arrange
	var got *url.URL
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","searchResult3":{"album":[`+
			`{"id":"al-1","name":"Give 'Em Enough Rope","artist":"The Clash","artistId":"ar-1","songCount":2},{"id":"al-4","name":"Enough Rope"}]}}}`)
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL)

	// Act
	albums, err := c.SearchAlbums(t.Context(), testCreds, "enough rope", 2)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if want := "/rest/search3"; got.Path != want {
		t.Errorf("path = %q, want %q", got.Path, want)
	}
	if want := "albumCount=2&artistCount=0&c=gonos&f=json&query=enough+rope&s=def&songCount=0&t=abc&u=bob&v=1.16.1"; got.RawQuery != want {
		t.Errorf("query = %q, want %q", got.RawQuery, want)
	}
	want := []Album{{ID: "al-1", Name: "Give 'Em Enough Rope", Artist: "The Clash", ArtistID: "ar-1"}, {ID: "al-4", Name: "Enough Rope"}}
	if !slices.Equal(albums, want) {
		t.Errorf("albums = %+v, want %+v", albums, want)
	}
}

func TestSearchSongs(t *testing.T) {
	// Arrange
	var got *url.URL
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","searchResult3":{"song":[`+
			`{"id":"tr-2","title":"English Civil War","isDir":false,"album":"Give 'Em Enough Rope","albumId":"al-1","artist":"The Clash","artistId":"ar-1",`+
			`"track":2,"duration":215,"suffix":"flac","contentType":"audio/flac"},`+
			`{"id":"tr-9","title":"Civil War"}]}}}`)
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL)

	// Act
	songs, err := c.SearchSongs(t.Context(), testCreds, "civil", 2)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if want := "/rest/search3"; got.Path != want {
		t.Errorf("path = %q, want %q", got.Path, want)
	}
	if want := "albumCount=0&artistCount=0&c=gonos&f=json&query=civil&s=def&songCount=2&t=abc&u=bob&v=1.16.1"; got.RawQuery != want {
		t.Errorf("query = %q, want %q", got.RawQuery, want)
	}
	want := []Song{
		{
			ID: "tr-2", Title: "English Civil War", Artist: "The Clash", Album: "Give 'Em Enough Rope", ArtistID: "ar-1", AlbumID: "al-1",
			Track: 2, Duration: 215, ContentType: "audio/flac",
		},
		{ID: "tr-9", Title: "Civil War"},
	}
	if !slices.Equal(songs, want) {
		t.Errorf("songs = %+v, want %+v", songs, want)
	}
}

func TestSearchCount(t *testing.T) {
	tests := []struct {
		name      string
		count     int
		wantCalls int
		want      int // items of each kind
	}{
		{"server sends more than the count", 2, 3, 2},
		{"count zero", 0, 0, 0},
		{"negative count", -1, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange: a server that sends three items of each kind for every call
			calls := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls++
				io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","searchResult3":{`+
					`"artist":[{"id":"ar-1"},{"id":"ar-2"},{"id":"ar-3"}],`+
					`"album":[{"id":"al-1"},{"id":"al-2"},{"id":"al-3"}],`+
					`"song":[{"id":"tr-1"},{"id":"tr-2"},{"id":"tr-3"}]}}}`)
			}))
			defer srv.Close()
			c := newTestClient(t, srv.URL)

			// Act
			artists, errArtists := c.SearchArtists(t.Context(), testCreds, "cla", tt.count)
			albums, errAlbums := c.SearchAlbums(t.Context(), testCreds, "cla", tt.count)
			songs, errSongs := c.SearchSongs(t.Context(), testCreds, "cla", tt.count)

			// Assert
			if err := errors.Join(errArtists, errAlbums, errSongs); err != nil {
				t.Fatal(err)
			}
			if calls != tt.wantCalls {
				t.Errorf("calls = %d, want %d", calls, tt.wantCalls)
			}
			if len(artists) != tt.want || len(albums) != tt.want || len(songs) != tt.want {
				t.Errorf("got %d artists, %d albums and %d songs, want %d of each", len(artists), len(albums), len(songs), tt.want)
			}
		})
	}
}

func TestSearchError(t *testing.T) {
	// Arrange: the password changed after the login
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"failed","version":"1.16.1","error":{"code":40,"message":"Wrong username or password"}}}`)
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL)

	// Act
	_, errArtists := c.SearchArtists(t.Context(), testCreds, "cla", 10)
	_, errAlbums := c.SearchAlbums(t.Context(), testCreds, "cla", 10)
	_, errSongs := c.SearchSongs(t.Context(), testCreds, "cla", 10)

	// Assert: the caller can still read the error code
	for _, err := range []error{errArtists, errAlbums, errSongs} {
		if e, ok := errors.AsType[*Error](err); !ok || e.Code != CodeWrongCredentials {
			t.Errorf("error = %v, want Subsonic error code %d", err, CodeWrongCredentials)
		}
	}
}
