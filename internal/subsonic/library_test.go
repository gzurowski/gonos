package subsonic

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"testing"

	"github.com/gzurowski/gonos/internal/subsonic/subsonictest"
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
				`{"name":"C","artist":[{"id":"16","name":"CARNÚN","coverArt":"ar-16","albumCount":1},{"id":"27","name":"Chi.Otic"}]},` +
				`{"name":"I","artist":[{"id":"13","name":"IOK-1"}]}]}`,
			[]Artist{{ID: "16", Name: "CARNÚN", CoverArt: "ar-16"}, {ID: "27", Name: "Chi.Otic"}, {ID: "13", Name: "IOK-1"}},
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
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","artist":{"id":"ar-1","name":"CARNÚN","albumCount":1,"album":[`+
			`{"id":"al-1","name":"First Album"}]}}}`)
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
	if want := (Artist{ID: "ar-1", Name: "CARNÚN"}); a != want {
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
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","artist":{"id":"16","name":"CARNÚN","albumCount":2,"album":[`+
			`{"id":"al-2","name":"Second Album","artist":"CARNÚN","artistId":"16","coverArt":"al-2","year":2012},{"id":"al-1","name":"First Album"}]}}}`)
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
		{ID: "al-2", Name: "Second Album", Artist: "CARNÚN", ArtistID: "16", CoverArt: "al-2"},
		{ID: "al-1", Name: "First Album"},
	}
	if !slices.Equal(albums, want) {
		t.Errorf("albums = %+v, want %+v", albums, want)
	}
}

func TestAlbum(t *testing.T) {
	// Arrange: an album with a song, which has its own ID
	var got *url.URL
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","album":{"id":"al-1","name":"First Album","artist":"CARNÚN","artistId":"ar-1","songCount":1,"song":[`+
			`{"id":"tr-1","title":"First Song"}]}}}`)
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL)

	// Act
	a, err := c.Album(t.Context(), testCreds, "al-1")

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if want := "/rest/getAlbum"; got.Path != want {
		t.Errorf("path = %q, want %q", got.Path, want)
	}
	if id := got.Query().Get("id"); id != "al-1" {
		t.Errorf("id = %q, want %q", id, "al-1")
	}
	if want := (Album{ID: "al-1", Name: "First Album", Artist: "CARNÚN", ArtistID: "ar-1"}); a != want {
		t.Errorf("album = %+v, want %+v", a, want)
	}
}

func TestAlbumRejectsEmptyResponse(t *testing.T) {
	// Arrange: an answer that is not an error and has no album
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1"}}`)
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL)

	// Act
	_, err := c.Album(t.Context(), testCreds, "al-1")

	// Assert
	if err == nil {
		t.Error("err = nil, want an error")
	}
}

func TestAlbumSongs(t *testing.T) {
	// Arrange
	var got *url.URL
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","album":{"id":"al-1","name":"First Album","songCount":2,"song":[`+
			`{"id":"tr-1","title":"First Song","isDir":false,"album":"First Album","albumId":"al-1","artist":"CARNÚN","artistId":"ar-1",`+
			`"track":1,"duration":103,"suffix":"mp3","contentType":"audio/mpeg"},`+
			`{"id":"tr-2","title":"Second Song"}]}}}`)
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL)

	// Act
	songs, err := c.AlbumSongs(t.Context(), testCreds, "al-1")

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if want := "/rest/getAlbum"; got.Path != want {
		t.Errorf("path = %q, want %q", got.Path, want)
	}
	if id := got.Query().Get("id"); id != "al-1" {
		t.Errorf("id = %q, want %q", id, "al-1")
	}
	want := []Song{
		{
			ID: "tr-1", Title: "First Song", Artist: "CARNÚN", Album: "First Album", ArtistID: "ar-1", AlbumID: "al-1",
			Track: 1, Duration: 103, ContentType: "audio/mpeg",
		},
		{ID: "tr-2", Title: "Second Song"},
	}
	if !slices.Equal(songs, want) {
		t.Errorf("songs = %+v, want %+v", songs, want)
	}
}

func TestSong(t *testing.T) {
	// Arrange
	var got *url.URL
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","song":`+
			`{"id":"tr-2","title":"Second Song","isDir":false,"album":"First Album","albumId":"al-1","artist":"CARNÚN","artistId":"ar-1",`+
			`"track":2,"duration":215,"suffix":"flac","contentType":"audio/flac","transcodedSuffix":"mp3","transcodedContentType":"audio/mpeg",`+
			`"starred":"2026-11-30T19:05:11Z","coverArt":"tr-2"}}}`)
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL)

	// Act
	sg, err := c.Song(t.Context(), testCreds, "tr-2")

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if want := "/rest/getSong"; got.Path != want {
		t.Errorf("path = %q, want %q", got.Path, want)
	}
	if id := got.Query().Get("id"); id != "tr-2" {
		t.Errorf("id = %q, want %q", id, "tr-2")
	}
	want := Song{
		ID: "tr-2", Title: "Second Song", Artist: "CARNÚN", Album: "First Album", ArtistID: "ar-1", AlbumID: "al-1",
		Track: 2, Duration: 215, ContentType: "audio/flac", TranscodedContentType: "audio/mpeg", Starred: "2026-11-30T19:05:11Z",
		CoverArt: "tr-2",
	}
	if sg != want {
		t.Errorf("song = %+v, want %+v", sg, want)
	}
}

func TestSongRejectsEmptyResponse(t *testing.T) {
	// Arrange: an answer that is not an error and has no song
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1"}}`)
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL)

	// Act
	_, err := c.Song(t.Context(), testCreds, "tr-2")

	// Assert
	if err == nil {
		t.Error("err = nil, want an error")
	}
}

func TestAlbums(t *testing.T) {
	tests := []struct {
		name      string
		offset    int
		size      int
		wantCalls []string // size and offset of each call
		want      int      // albums returned, from offset on
	}{
		{"first page", 0, 100, []string{"100 from 0"}, 100},
		{"later page", 40, 25, []string{"25 from 40"}, 25},
		{"last page, not full", 200, 100, []string{"100 from 200"}, 50},
		{"offset past the end", 300, 100, []string{"100 from 300"}, 0},
		{"size zero", 0, 0, nil, 0},
		{"negative size", 0, -1, nil, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			fake := &subsonictest.AlbumList{Total: 250}
			srv := httptest.NewServer(fake)
			defer srv.Close()
			c := newTestClient(t, srv.URL)

			// Act
			got, err := c.Albums(t.Context(), testCreds, AlbumList{Type: "starred"}, tt.offset, tt.size)

			// Assert
			if err != nil {
				t.Fatal(err)
			}
			var calls []string
			for _, query := range fake.Calls {
				if listType := query.Get("type"); listType != "starred" {
					t.Errorf("type = %q, want %q", listType, "starred")
				}
				calls = append(calls, query.Get("size")+" from "+query.Get("offset"))
			}
			if !slices.Equal(calls, tt.wantCalls) {
				t.Errorf("calls = %q, want %q", calls, tt.wantCalls)
			}
			want := make([]Album, tt.want)
			for i := range want {
				n := strconv.Itoa(tt.offset + i)
				want[i] = Album{ID: "al-" + n, Name: "Album " + n}
			}
			if !slices.Equal(got, want) {
				t.Errorf("got %d albums, want the %d from %d on in the order of the list", len(got), tt.want, tt.offset)
			}
		})
	}
}

func TestAlbumsLongPage(t *testing.T) {
	// Arrange: a server that sends more albums than it is asked for
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, subsonictest.AlbumListJSON(0, 5))
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL)

	// Act
	got, err := c.Albums(t.Context(), testCreds, AlbumList{Type: "newest"}, 0, 3)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	want := []Album{{ID: "al-0", Name: "Album 0"}, {ID: "al-1", Name: "Album 1"}, {ID: "al-2", Name: "Album 2"}}
	if !slices.Equal(got, want) {
		t.Errorf("albums = %v, want %v", got, want)
	}
}

func TestAlbumCount(t *testing.T) {
	tests := []struct {
		name     string
		albums   int // in the list on the server
		lo, hi   int
		want     int
		maxCalls int
	}{
		{"range of one number", 37, 37, 37, 37, 0},
		// 20 answers are enough: 2 to the power of 20 is more than a million.
		{"large range", 37_412, 100, 1_000_000, 37_412, 20},
		{"list longer than the range", 5000, 0, 1000, 1000, 10},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			fake := &subsonictest.AlbumList{Total: tt.albums}
			srv := httptest.NewServer(fake)
			defer srv.Close()
			c := newTestClient(t, srv.URL)

			// Act
			got, err := c.AlbumCount(t.Context(), testCreds, AlbumList{Type: "newest"}, tt.lo, tt.hi)

			// Assert
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("count = %d, want %d", got, tt.want)
			}
			if len(fake.Calls) > tt.maxCalls {
				t.Errorf("%d calls, want at most %d", len(fake.Calls), tt.maxCalls)
			}
			for _, query := range fake.Calls {
				if listType, size := query.Get("type"), query.Get("size"); listType != "newest" || size != "1" {
					t.Errorf("call for %s albums of the type %q, want 1 of the type %q", size, listType, "newest")
				}
			}
		})
	}
}

func TestAlbumCountEveryEnd(t *testing.T) {
	// Arrange
	const lo, hi = 0, 20
	fake := &subsonictest.AlbumList{}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	c := newTestClient(t, srv.URL)

	for albums := lo; albums <= hi; albums++ {
		fake.Total, fake.Calls = albums, nil

		// Act
		got, err := c.AlbumCount(t.Context(), testCreds, AlbumList{Type: "newest"}, lo, hi)

		// Assert
		if err != nil {
			t.Fatal(err)
		}
		if got != albums {
			t.Errorf("count = %d, want %d", got, albums)
		}
	}
}

func TestAlbumCountError(t *testing.T) {
	// Arrange: the second call fails
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		if calls == 2 {
			io.WriteString(w, `{"subsonic-response":{"status":"failed","version":"1.16.1","error":{"code":0,"message":"Generic error"}}}`)
			return
		}
		io.WriteString(w, subsonictest.AlbumListJSON(0, 1))
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL)

	// Act
	got, err := c.AlbumCount(t.Context(), testCreds, AlbumList{Type: "newest"}, 0, 1000)

	// Assert: a count that is not complete is not returned
	if err == nil {
		t.Error("no error, want one")
	}
	if got != 0 {
		t.Errorf("count = %d, want 0", got)
	}
}

func TestGenres(t *testing.T) {
	tests := []struct {
		name   string
		genres string // the result in the response
		want   []Genre
	}{
		{
			"two genres",
			`{"genre":[{"songCount":28,"albumCount":3,"value":"Hip-Hop/Rap"},{"songCount":6,"albumCount":0,"value":"Rock & Roll"}]}`,
			[]Genre{{Name: "Hip-Hop/Rap", AlbumCount: 3}, {Name: "Rock & Roll"}},
		},
		{"empty library", `{}`, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var gotPath string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath = r.URL.Path
				io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","genres":`+tt.genres+`}}`)
			}))
			defer srv.Close()
			c := newTestClient(t, srv.URL)

			// Act
			got, err := c.Genres(t.Context(), testCreds)

			// Assert
			if err != nil {
				t.Fatal(err)
			}
			if want := "/rest/getGenres"; gotPath != want {
				t.Errorf("path = %q, want %q", gotPath, want)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("genres = %v, want %v", got, tt.want)
			}
		})
	}
}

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
			`{"id":"tr-2","title":"Second Song","isDir":false,"album":"First Album","artist":"CARNÚN","track":2,"duration":215,"suffix":"flac","contentType":"audio/flac"},`+
			`{"id":"tr-7","title":"Other Song"}]}}}`)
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
		{ID: "tr-2", Title: "Second Song", Artist: "CARNÚN", Album: "First Album", Track: 2, Duration: 215, ContentType: "audio/flac"},
		{ID: "tr-7", Title: "Other Song"},
	}
	if !slices.Equal(songs, want) {
		t.Errorf("songs = %+v, want %+v", songs, want)
	}
}

// starCalls are the two calls that change the star of a song.
var starCalls = []struct {
	endpoint string
	call     func(*Client, context.Context, Credentials, string) error
}{
	{"star", (*Client).Star},
	{"unstar", (*Client).Unstar},
}

func TestStarCalls(t *testing.T) {
	for _, tt := range starCalls {
		t.Run(tt.endpoint, func(t *testing.T) {
			// Arrange
			var got *url.URL
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got = r.URL
				io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1"}}`)
			}))
			defer srv.Close()
			c := newTestClient(t, srv.URL)

			// Act
			err := tt.call(c, t.Context(), testCreds, "tr-7")

			// Assert
			if err != nil {
				t.Fatal(err)
			}
			if want := "/rest/" + tt.endpoint; got.Path != want {
				t.Errorf("path = %q, want %q", got.Path, want)
			}
			if want := "c=gonos&f=json&id=tr-7&s=def&t=abc&u=bob&v=1.16.1"; got.RawQuery != want {
				t.Errorf("query = %q, want %q", got.RawQuery, want)
			}
		})
	}
}

func TestStarCallsError(t *testing.T) {
	// Arrange: a server that does not know the song
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"failed","version":"1.16.1","error":{"code":70,"message":"Song not found"}}}`)
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL)

	for _, tt := range starCalls {
		t.Run(tt.endpoint, func(t *testing.T) {
			// Act
			err := tt.call(c, t.Context(), testCreds, "tr-7")

			// Assert: the caller learns that the star did not change
			if e, ok := errors.AsType[*Error](err); !ok || e.Code != CodeNotFound {
				t.Errorf("error = %v, want Subsonic error code %d", err, CodeNotFound)
			}
		})
	}
}
