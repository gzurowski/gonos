package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// newTestSubsonicClient returns a client for the server at rawURL.
func newTestSubsonicClient(t *testing.T, rawURL string) *subsonicClient {
	t.Helper()
	base, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	return newSubsonicClient(base)
}

func TestPasswordHash(t *testing.T) {
	// Act: the example from the OpenSubsonic API reference
	got := passwordHash("sesame", "c19b2d")

	// Assert
	if want := "26719a1196d2a940705a59634eb18eab"; got != want {
		t.Errorf("hash = %q, want %q", got, want)
	}
}

func TestNewCredentials(t *testing.T) {
	// Act
	a := newCredentials("bob", "sesame")
	b := newCredentials("bob", "sesame")

	// Assert
	if a.user != "bob" {
		t.Errorf("user = %q, want %q", a.user, "bob")
	}
	if want := passwordHash("sesame", a.salt); a.hash != want {
		t.Errorf("hash = %q, want %q", a.hash, want)
	}
	if a.salt == b.salt {
		t.Errorf("salt %q used twice, want a new one each time", a.salt)
	}
}

func TestPing(t *testing.T) {
	tests := []struct {
		name     string
		basePath string
		wantPath string
	}{
		{"no base path", "", "/rest/ping"},
		{"base path", "/music", "/music/rest/ping"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var got *url.URL
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got = r.URL
				io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1"}}`)
			}))
			defer srv.Close()
			c := newTestSubsonicClient(t, srv.URL+tt.basePath)

			// Act
			err := c.ping(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"})

			// Assert
			if err != nil {
				t.Fatal(err)
			}
			if got.Path != tt.wantPath {
				t.Errorf("path = %q, want %q", got.Path, tt.wantPath)
			}
			if want := "c=gonos&f=json&s=def&t=abc&u=bob&v=1.16.1"; got.RawQuery != want {
				t.Errorf("query = %q, want %q", got.RawQuery, want)
			}
		})
	}
}

func TestPingRejects(t *testing.T) {
	tests := []struct {
		name     string
		status   int
		body     string
		wantCode int // of a subsonicError; 0 for any other error
	}{
		{"wrong password", http.StatusOK, `{"subsonic-response":{"status":"failed","version":"1.16.1","error":{"code":40,"message":"Wrong username or password"}}}`, 40},
		{"HTTP error", http.StatusBadGateway, `{"subsonic-response":{"status":"ok"}}`, 0},
		{"not JSON", http.StatusOK, "<html>", 0},
		{"no status", http.StatusOK, `{}`, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				io.WriteString(w, tt.body)
			}))
			defer srv.Close()
			c := newTestSubsonicClient(t, srv.URL)

			// Act
			err := c.ping(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"})

			// Assert
			if err == nil {
				t.Fatal("no error, want one")
			}
			var code int
			if e, ok := errors.AsType[*subsonicError](err); ok {
				code = e.Code
			}
			if code != tt.wantCode {
				t.Errorf("error = %v, want Subsonic error code %d", err, tt.wantCode)
			}
		})
	}
}

func TestArtists(t *testing.T) {
	tests := []struct {
		name    string
		artists string // the result in the response
		want    []artist
	}{
		{
			"two indexes",
			`{"ignoredArticles":"The","index":[` +
				`{"name":"C","artist":[{"id":"16","name":"CARNÚN","coverArt":"ar-16","albumCount":1},{"id":"27","name":"Chi.Otic"}]},` +
				`{"name":"I","artist":[{"id":"13","name":"IOK-1"}]}]}`,
			[]artist{{ID: "16", Name: "CARNÚN", CoverArt: "ar-16"}, {ID: "27", Name: "Chi.Otic"}, {ID: "13", Name: "IOK-1"}},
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
			c := newTestSubsonicClient(t, srv.URL)

			// Act
			got, err := c.artists(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"})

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
	c := newTestSubsonicClient(t, srv.URL)

	// Act
	got, err := c.artists(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"})

	// Assert: the caller can still read the error code
	if e, ok := errors.AsType[*subsonicError](err); !ok || e.Code != codeWrongCredentials {
		t.Errorf("error = %v, want Subsonic error code %d", err, codeWrongCredentials)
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
	c := newTestSubsonicClient(t, srv.URL)

	// Act
	a, err := c.artist(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "ar-1")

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
	if want := (artist{ID: "ar-1", Name: "CARNÚN"}); a != want {
		t.Errorf("artist = %+v, want %+v", a, want)
	}
}

func TestArtistRejectsEmptyResponse(t *testing.T) {
	// Arrange: an answer that is not an error and has no artist
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1"}}`)
	}))
	defer srv.Close()
	c := newTestSubsonicClient(t, srv.URL)

	// Act
	_, err := c.artist(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "ar-1")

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
	c := newTestSubsonicClient(t, srv.URL)

	// Act
	albums, err := c.artistAlbums(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, artistID)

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
	want := []album{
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
	c := newTestSubsonicClient(t, srv.URL)

	// Act
	a, err := c.album(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "al-1")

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
	if want := (album{ID: "al-1", Name: "First Album", Artist: "CARNÚN", ArtistID: "ar-1"}); a != want {
		t.Errorf("album = %+v, want %+v", a, want)
	}
}

func TestAlbumRejectsEmptyResponse(t *testing.T) {
	// Arrange: an answer that is not an error and has no album
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1"}}`)
	}))
	defer srv.Close()
	c := newTestSubsonicClient(t, srv.URL)

	// Act
	_, err := c.album(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "al-1")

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
	c := newTestSubsonicClient(t, srv.URL)

	// Act
	songs, err := c.albumSongs(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "al-1")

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
	want := []song{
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
	c := newTestSubsonicClient(t, srv.URL)

	// Act
	sg, err := c.song(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "tr-2")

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
	want := song{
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
	c := newTestSubsonicClient(t, srv.URL)

	// Act
	_, err := c.song(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "tr-2")

	// Assert
	if err == nil {
		t.Error("err = nil, want an error")
	}
}

// fakeAlbumList is a Subsonic server with one list of albums, which have
// the IDs "al-0", "al-1" and so on. It keeps the query of each call.
type fakeAlbumList struct {
	albums int // in the list
	calls  []url.Values
}

func (f *fakeAlbumList) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/rest/getAlbumList2" {
		http.NotFound(w, r)
		return
	}
	// More calls than any test needs: a client that does not stop fails quickly.
	if len(f.calls) == 100 {
		http.Error(w, "too many calls", http.StatusTooManyRequests)
		return
	}
	query := r.URL.Query()
	f.calls = append(f.calls, query)
	size, _ := strconv.Atoi(query.Get("size"))
	offset, _ := strconv.Atoi(query.Get("offset"))
	first := min(offset, f.albums)
	io.WriteString(w, albumListJSON(first, min(first+size, f.albums)))
}

// albumListJSON returns a response of getAlbumList2 with the albums from first to last-1.
func albumListJSON(first, last int) string {
	var b strings.Builder
	b.WriteString(`{"subsonic-response":{"status":"ok","version":"1.16.1","albumList2":{"album":[`)
	for i := first; i < last; i++ {
		if i > first {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, `{"id":"al-%d","name":"Album %d","songCount":9}`, i, i)
	}
	b.WriteString(`]}}}`)
	return b.String()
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
			fake := &fakeAlbumList{albums: 250}
			srv := httptest.NewServer(fake)
			defer srv.Close()
			c := newTestSubsonicClient(t, srv.URL)

			// Act
			got, err := c.albums(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, albumList{listType: "starred"}, tt.offset, tt.size)

			// Assert
			if err != nil {
				t.Fatal(err)
			}
			var calls []string
			for _, query := range fake.calls {
				if listType := query.Get("type"); listType != "starred" {
					t.Errorf("type = %q, want %q", listType, "starred")
				}
				calls = append(calls, query.Get("size")+" from "+query.Get("offset"))
			}
			if !slices.Equal(calls, tt.wantCalls) {
				t.Errorf("calls = %q, want %q", calls, tt.wantCalls)
			}
			want := make([]album, tt.want)
			for i := range want {
				n := strconv.Itoa(tt.offset + i)
				want[i] = album{ID: "al-" + n, Name: "Album " + n}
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
		io.WriteString(w, albumListJSON(0, 5))
	}))
	defer srv.Close()
	c := newTestSubsonicClient(t, srv.URL)

	// Act
	got, err := c.albums(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, albumList{listType: "newest"}, 0, 3)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	want := []album{{ID: "al-0", Name: "Album 0"}, {ID: "al-1", Name: "Album 1"}, {ID: "al-2", Name: "Album 2"}}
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
			fake := &fakeAlbumList{albums: tt.albums}
			srv := httptest.NewServer(fake)
			defer srv.Close()
			c := newTestSubsonicClient(t, srv.URL)

			// Act
			got, err := c.albumCount(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, albumList{listType: "newest"}, tt.lo, tt.hi)

			// Assert
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("count = %d, want %d", got, tt.want)
			}
			if len(fake.calls) > tt.maxCalls {
				t.Errorf("%d calls, want at most %d", len(fake.calls), tt.maxCalls)
			}
			for _, query := range fake.calls {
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
	fake := &fakeAlbumList{}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	c := newTestSubsonicClient(t, srv.URL)

	for albums := lo; albums <= hi; albums++ {
		fake.albums, fake.calls = albums, nil

		// Act
		got, err := c.albumCount(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, albumList{listType: "newest"}, lo, hi)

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
		io.WriteString(w, albumListJSON(0, 1))
	}))
	defer srv.Close()
	c := newTestSubsonicClient(t, srv.URL)

	// Act
	got, err := c.albumCount(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, albumList{listType: "newest"}, 0, 1000)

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
		want   []genre
	}{
		{
			"two genres",
			`{"genre":[{"songCount":28,"albumCount":3,"value":"Hip-Hop/Rap"},{"songCount":6,"albumCount":0,"value":"Rock & Roll"}]}`,
			[]genre{{Name: "Hip-Hop/Rap", AlbumCount: 3}, {Name: "Rock & Roll"}},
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
			c := newTestSubsonicClient(t, srv.URL)

			// Act
			got, err := c.genres(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"})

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
		want      []playlist
	}{
		{
			"two playlists",
			`{"playlist":[{"id":"pl-1","name":"Road Trip","comment":"","owner":"bob","songCount":2,"duration":318,"coverArt":"pl-1"},` +
				`{"id":"pl-2","name":"Rock & Roll","owner":"alice","songCount":0,"duration":0,"public":true}]}`,
			[]playlist{{ID: "pl-1", Name: "Road Trip", CoverArt: "pl-1"}, {ID: "pl-2", Name: "Rock & Roll"}},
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
			c := newTestSubsonicClient(t, srv.URL)

			// Act
			got, err := c.playlists(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"})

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
	c := newTestSubsonicClient(t, srv.URL)

	// Act
	songs, err := c.playlistSongs(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "pl-1")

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
	want := []song{
		{ID: "tr-2", Title: "Second Song", Artist: "CARNÚN", Album: "First Album", Track: 2, Duration: 215, ContentType: "audio/flac"},
		{ID: "tr-7", Title: "Other Song"},
	}
	if !slices.Equal(songs, want) {
		t.Errorf("songs = %+v, want %+v", songs, want)
	}
}

func TestSearchArtists(t *testing.T) {
	// Arrange: a query that would add a parameter if it were sent unescaped
	const query = "car&u=mallory"
	var got *url.URL
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","searchResult3":{"artist":[`+
			`{"id":"ar-1","name":"CARNÚN","coverArt":"ar-1","albumCount":2},{"id":"ar-2","name":"Carousel"}]}}}`)
	}))
	defer srv.Close()
	c := newTestSubsonicClient(t, srv.URL)

	// Act
	artists, err := c.searchArtists(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, query, 2)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if want := "/rest/search3"; got.Path != want {
		t.Errorf("path = %q, want %q", got.Path, want)
	}
	if want := "albumCount=0&artistCount=2&c=gonos&f=json&query=car%26u%3Dmallory&s=def&songCount=0&t=abc&u=bob&v=1.16.1"; got.RawQuery != want {
		t.Errorf("query = %q, want %q", got.RawQuery, want)
	}
	want := []artist{{ID: "ar-1", Name: "CARNÚN", CoverArt: "ar-1"}, {ID: "ar-2", Name: "Carousel"}}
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
			`{"id":"al-1","name":"First Album","artist":"CARNÚN","artistId":"ar-1","songCount":2},{"id":"al-4","name":"First Light"}]}}}`)
	}))
	defer srv.Close()
	c := newTestSubsonicClient(t, srv.URL)

	// Act
	albums, err := c.searchAlbums(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "first album", 2)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if want := "/rest/search3"; got.Path != want {
		t.Errorf("path = %q, want %q", got.Path, want)
	}
	if want := "albumCount=2&artistCount=0&c=gonos&f=json&query=first+album&s=def&songCount=0&t=abc&u=bob&v=1.16.1"; got.RawQuery != want {
		t.Errorf("query = %q, want %q", got.RawQuery, want)
	}
	want := []album{{ID: "al-1", Name: "First Album", Artist: "CARNÚN", ArtistID: "ar-1"}, {ID: "al-4", Name: "First Light"}}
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
			`{"id":"tr-2","title":"Second Song","isDir":false,"album":"First Album","albumId":"al-1","artist":"CARNÚN","artistId":"ar-1",`+
			`"track":2,"duration":215,"suffix":"flac","contentType":"audio/flac"},`+
			`{"id":"tr-9","title":"Second Thoughts"}]}}}`)
	}))
	defer srv.Close()
	c := newTestSubsonicClient(t, srv.URL)

	// Act
	songs, err := c.searchSongs(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "second", 2)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if want := "/rest/search3"; got.Path != want {
		t.Errorf("path = %q, want %q", got.Path, want)
	}
	if want := "albumCount=0&artistCount=0&c=gonos&f=json&query=second&s=def&songCount=2&t=abc&u=bob&v=1.16.1"; got.RawQuery != want {
		t.Errorf("query = %q, want %q", got.RawQuery, want)
	}
	want := []song{
		{
			ID: "tr-2", Title: "Second Song", Artist: "CARNÚN", Album: "First Album", ArtistID: "ar-1", AlbumID: "al-1",
			Track: 2, Duration: 215, ContentType: "audio/flac",
		},
		{ID: "tr-9", Title: "Second Thoughts"},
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
			c := newTestSubsonicClient(t, srv.URL)
			creds := credentials{user: "bob", hash: "abc", salt: "def"}

			// Act
			artists, errArtists := c.searchArtists(t.Context(), creds, "car", tt.count)
			albums, errAlbums := c.searchAlbums(t.Context(), creds, "car", tt.count)
			songs, errSongs := c.searchSongs(t.Context(), creds, "car", tt.count)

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
	c := newTestSubsonicClient(t, srv.URL)
	creds := credentials{user: "bob", hash: "abc", salt: "def"}

	// Act
	_, errArtists := c.searchArtists(t.Context(), creds, "car", 10)
	_, errAlbums := c.searchAlbums(t.Context(), creds, "car", 10)
	_, errSongs := c.searchSongs(t.Context(), creds, "car", 10)

	// Assert: the caller can still read the error code
	for _, err := range []error{errArtists, errAlbums, errSongs} {
		if e, ok := errors.AsType[*subsonicError](err); !ok || e.Code != codeWrongCredentials {
			t.Errorf("error = %v, want Subsonic error code %d", err, codeWrongCredentials)
		}
	}
}

func TestMusicFolders(t *testing.T) {
	tests := []struct {
		name         string
		musicFolders string // the result in the response
		want         []musicFolder
	}{
		{
			"two music folders",
			`{"musicFolder":[{"id":0,"name":"music"},{"id":1,"name":"Audio Books"}]}`,
			[]musicFolder{{ID: 0, Name: "music"}, {ID: 1, Name: "Audio Books"}},
		},
		{"no music folders", `{}`, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var gotPath string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath = r.URL.Path
				io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","musicFolders":`+tt.musicFolders+`}}`)
			}))
			defer srv.Close()
			c := newTestSubsonicClient(t, srv.URL)

			// Act
			got, err := c.musicFolders(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"})

			// Assert
			if err != nil {
				t.Fatal(err)
			}
			if want := "/rest/getMusicFolders"; gotPath != want {
				t.Errorf("path = %q, want %q", gotPath, want)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("music folders = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMusicFolderDirectories(t *testing.T) {
	tests := []struct {
		name          string
		musicFolderID int
		indexes       string // the result in the response
		want          []directory
	}{
		{
			// A server can give its first music folder the ID 0.
			"two indexes",
			0,
			`{"ignoredArticles":"","lastModified":0,"index":[` +
				`{"name":"c","artist":[{"id":"al-3","name":"CARNÚN","albumCount":1},{"id":"al-9","name":"Chi.Otic","albumCount":0}]},` +
				`{"name":"i","artist":[{"id":"al-4","name":"IOK-1","albumCount":2}]}]}`,
			[]directory{
				{ID: "al-3", Name: "CARNÚN", AlbumCount: new(1)},
				{ID: "al-9", Name: "Chi.Otic", AlbumCount: new(0)},
				{ID: "al-4", Name: "IOK-1", AlbumCount: new(2)},
			},
		},
		{"empty music folder", 2, `{"ignoredArticles":"","lastModified":0,"index":[]}`, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var got *url.URL
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got = r.URL
				io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","indexes":`+tt.indexes+`}}`)
			}))
			defer srv.Close()
			c := newTestSubsonicClient(t, srv.URL)

			// Act
			dirs, err := c.musicFolderDirectories(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, tt.musicFolderID)

			// Assert
			if err != nil {
				t.Fatal(err)
			}
			if want := "/rest/getIndexes"; got.Path != want {
				t.Errorf("path = %q, want %q", got.Path, want)
			}
			if id, want := got.Query().Get("musicFolderId"), strconv.Itoa(tt.musicFolderID); id != want {
				t.Errorf("musicFolderId = %q, want %q", id, want)
			}
			// The counts are pointers, so the values are compared, not the addresses.
			if !reflect.DeepEqual(dirs, tt.want) {
				t.Errorf("directories = %v, want %v", dirs, tt.want)
			}
		})
	}
}

func TestDirectoryContent(t *testing.T) {
	tests := []struct {
		name      string
		directory string // the result in the response
		wantDirs  []directory
		wantSongs []song
	}{
		{
			// The entries are not sorted by kind: isDir decides, not the position.
			"directories and songs",
			`{"id":"al-3","name":"CARNÚN","child":[` +
				`{"id":"al-5","title":"First Album","isDir":true,"artist":"","coverArt":"al-5","parent":"al-3","mediaType":"album"},` +
				`{"id":"tr-2","title":"Second Song","isDir":false,"album":"CARNÚN","albumId":"al-3","artist":"CARNÚN","artistId":"ar-1",` +
				`"track":2,"duration":215,"contentType":"audio/flac","starred":"2026-12-01T10:00:00Z","parent":"al-3","mediaType":"song"},` +
				`{"id":"al-6","title":"Live","isDir":true,"artist":"","parent":"al-3","mediaType":"album"},` +
				`{"id":"tr-7","title":"other.mp3","isDir":false}]}`,
			[]directory{{ID: "al-5", Name: "First Album", CoverArt: "al-5"}, {ID: "al-6", Name: "Live"}},
			[]song{
				{
					ID: "tr-2", Title: "Second Song", Artist: "CARNÚN", Album: "CARNÚN", ArtistID: "ar-1", AlbumID: "al-3",
					Track: 2, Duration: 215, ContentType: "audio/flac", Starred: "2026-12-01T10:00:00Z",
				},
				{ID: "tr-7", Title: "other.mp3"},
			},
		},
		{"empty directory", `{"id":"al-3","name":"CARNÚN"}`, nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var got *url.URL
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got = r.URL
				io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","directory":`+tt.directory+`}}`)
			}))
			defer srv.Close()
			c := newTestSubsonicClient(t, srv.URL)

			// Act
			d, err := c.directoryContent(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "al-3")

			// Assert
			if err != nil {
				t.Fatal(err)
			}
			if want := "/rest/getMusicDirectory"; got.Path != want {
				t.Errorf("path = %q, want %q", got.Path, want)
			}
			if id := got.Query().Get("id"); id != "al-3" {
				t.Errorf("id = %q, want %q", id, "al-3")
			}
			if want := (directory{ID: "al-3", Name: "CARNÚN"}); d.directory != want {
				t.Errorf("directory = %+v, want %+v", d.directory, want)
			}
			if !slices.Equal(d.dirs, tt.wantDirs) {
				t.Errorf("directories = %v, want %v", d.dirs, tt.wantDirs)
			}
			if !slices.Equal(d.songs, tt.wantSongs) {
				t.Errorf("songs = %+v, want %+v", d.songs, tt.wantSongs)
			}
		})
	}
}

func TestDirectoryContentRejectsEmptyResponse(t *testing.T) {
	// Arrange: an answer that is not an error and has no directory
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1"}}`)
	}))
	defer srv.Close()
	c := newTestSubsonicClient(t, srv.URL)

	// Act
	_, err := c.directoryContent(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "al-3")

	// Assert
	if err == nil {
		t.Error("err = nil, want an error")
	}
}

func TestStream(t *testing.T) {
	tests := []struct {
		name      string
		byteRange string
		wantRange []string // the Range headers that the server gets
		status    int
	}{
		{"whole song", "", nil, http.StatusOK},
		{"part of the song", "bytes=2-", []string{"bytes=2-"}, http.StatusPartialContent},
		{"range that the song does not have", "bytes=9-", []string{"bytes=9-"}, http.StatusRequestedRangeNotSatisfiable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var gotURL *url.URL
			var gotHeader http.Header
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotURL, gotHeader = r.URL, r.Header
				w.Header().Set("Content-Type", "audio/flac")
				w.WriteHeader(tt.status)
				io.WriteString(w, "audio")
			}))
			defer srv.Close()
			c := newTestSubsonicClient(t, srv.URL)

			// Act
			resp, err := c.stream(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "tr-7", tt.byteRange)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			body, err := io.ReadAll(resp.Body)

			// Assert
			if err != nil {
				t.Fatal(err)
			}
			if want := "/rest/stream"; gotURL.Path != want {
				t.Errorf("path = %q, want %q", gotURL.Path, want)
			}
			if want := "c=gonos&f=json&id=tr-7&s=def&t=abc&u=bob&v=1.16.1"; gotURL.RawQuery != want {
				t.Errorf("query = %q, want %q", gotURL.RawQuery, want)
			}
			if got, want := gotHeader.Get("Accept-Encoding"), "identity"; got != want {
				t.Errorf("Accept-Encoding = %q, want %q", got, want)
			}
			if got := gotHeader["Range"]; !slices.Equal(got, tt.wantRange) {
				t.Errorf("Range = %q, want %q", got, tt.wantRange)
			}
			if resp.StatusCode != tt.status {
				t.Errorf("status %d, want %d", resp.StatusCode, tt.status)
			}
			if got, want := resp.Header.Get("Content-Type"), "audio/flac"; got != want {
				t.Errorf("Content-Type = %q, want %q", got, want)
			}
			if got, want := string(body), "audio"; got != want {
				t.Errorf("body = %q, want %q", got, want)
			}
		})
	}
}

func TestStreamRejectsStatus(t *testing.T) {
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
				if r.URL.Path != "/rest/stream" {
					return
				}
				w.Header().Set("Location", "/elsewhere")
				w.WriteHeader(tt.status)
			}))
			defer srv.Close()
			c := newTestSubsonicClient(t, srv.URL)

			// Act
			resp, err := c.stream(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "tr-7", "")

			// Assert
			if err == nil {
				resp.Body.Close()
				t.Fatalf("status %d and no error, want an error", resp.StatusCode)
			}
		})
	}
}

func TestStreamRejectsDocument(t *testing.T) {
	const notFound = `{"subsonic-response":{"status":"failed","version":"1.16.1","error":{"code":70,"message":"Song not found"}}}`
	tests := []struct {
		name        string
		contentType string
		body        string
		wantCode    int // of a subsonicError; 0 for any other error
	}{
		{"error", "application/json", notFound, 70},
		{"content type with a parameter", "application/json; charset=utf-8", notFound, 70},
		{"no error", "application/json", `{"subsonic-response":{"status":"ok","version":"1.16.1"}}`, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange: a server that sends a document with status 200, as Gonic and Navidrome do
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", tt.contentType)
				io.WriteString(w, tt.body)
			}))
			defer srv.Close()
			c := newTestSubsonicClient(t, srv.URL)

			// Act
			resp, err := c.stream(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "tr-7", "")

			// Assert
			if err == nil {
				resp.Body.Close()
				t.Fatal("no error, want one")
			}
			var code int
			if e, ok := errors.AsType[*subsonicError](err); ok {
				code = e.Code
			}
			if code != tt.wantCode {
				t.Errorf("error = %v, want Subsonic error code %d", err, tt.wantCode)
			}
		})
	}
}

func TestStreamErrorOmitsCredentials(t *testing.T) {
	// Arrange: a server that refuses the connection
	srv := httptest.NewServer(nil)
	srv.Close()
	c := newTestSubsonicClient(t, srv.URL)
	creds := credentials{user: "bob", hash: "secret-hash", salt: "secret-salt"}

	// Act
	resp, err := c.stream(t.Context(), creds, "tr-7", "")

	// Assert
	if err == nil {
		resp.Body.Close()
		t.Fatal("no error, want one")
	}
	for _, secret := range []string{creds.hash, creds.salt} {
		if strings.Contains(err.Error(), secret) {
			t.Errorf("error %q contains %q", err, secret)
		}
	}
}

func TestCoverArt(t *testing.T) {
	// Arrange
	var gotURL *url.URL
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotURL = r.URL
		w.Header().Set("Content-Type", "image/jpeg")
		io.WriteString(w, "image")
	}))
	defer srv.Close()
	c := newTestSubsonicClient(t, srv.URL)

	// Act
	got, err := c.coverArt(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "al-2", 180)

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
	if want := "image/jpeg"; got.contentType != want {
		t.Errorf("content type = %q, want %q", got.contentType, want)
	}
	if want := "image"; string(got.data) != want {
		t.Errorf("data = %q, want %q", got.data, want)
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
			c := newTestSubsonicClient(t, srv.URL)

			// Act
			_, err := c.coverArt(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "al-2", 180)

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
		wantCode    int // of a subsonicError; 0 for any other error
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
			c := newTestSubsonicClient(t, srv.URL)

			// Act
			_, err := c.coverArt(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "al-2", 180)

			// Assert
			if err == nil {
				t.Fatal("no error, want one")
			}
			var code int
			if e, ok := errors.AsType[*subsonicError](err); ok {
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
		{"at the limit", subsonicMaxCoverArtSize, false},
		{"over the limit", subsonicMaxCoverArtSize + 1, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "image/jpeg")
				w.Write(make([]byte, tt.size))
			}))
			defer srv.Close()
			c := newTestSubsonicClient(t, srv.URL)

			// Act
			got, err := c.coverArt(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "al-2", 180)

			// Assert
			if gotErr := err != nil; gotErr != tt.wantErr {
				t.Fatalf("error = %v, want an error: %t", err, tt.wantErr)
			}
			if !tt.wantErr && len(got.data) != tt.size {
				t.Errorf("%d bytes, want %d", len(got.data), tt.size)
			}
		})
	}
}

func TestCoverArtErrorOmitsCredentials(t *testing.T) {
	// Arrange: a server that refuses the connection
	srv := httptest.NewServer(nil)
	srv.Close()
	c := newTestSubsonicClient(t, srv.URL)
	creds := credentials{user: "bob", hash: "secret-hash", salt: "secret-salt"}

	// Act
	_, err := c.coverArt(t.Context(), creds, "al-2", 180)

	// Assert
	if err == nil {
		t.Fatal("no error, want one")
	}
	for _, secret := range []string{creds.hash, creds.salt} {
		if strings.Contains(err.Error(), secret) {
			t.Errorf("error %q contains %q", err, secret)
		}
	}
}

func TestNowPlaying(t *testing.T) {
	// Arrange
	var got *url.URL
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1"}}`)
	}))
	defer srv.Close()
	c := newTestSubsonicClient(t, srv.URL)

	// Act
	err := c.nowPlaying(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "tr-7")

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if want := "/rest/scrobble"; got.Path != want {
		t.Errorf("path = %q, want %q", got.Path, want)
	}
	if want := "c=gonos&f=json&id=tr-7&s=def&submission=false&t=abc&u=bob&v=1.16.1"; got.RawQuery != want {
		t.Errorf("query = %q, want %q", got.RawQuery, want)
	}
}

func TestScrobble(t *testing.T) {
	// Arrange
	var got *url.URL
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1"}}`)
	}))
	defer srv.Close()
	c := newTestSubsonicClient(t, srv.URL)
	playedAt := time.Date(2026, 12, 23, 12, 0, 0, 250_000_000, time.UTC)

	// Act
	err := c.scrobble(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "tr-7", playedAt)

	// Assert: a finished play, with its start in milliseconds since 1970
	if err != nil {
		t.Fatal(err)
	}
	if want := "/rest/scrobble"; got.Path != want {
		t.Errorf("path = %q, want %q", got.Path, want)
	}
	if want := "c=gonos&f=json&id=tr-7&s=def&submission=true&t=abc&time=1798027200250&u=bob&v=1.16.1"; got.RawQuery != want {
		t.Errorf("query = %q, want %q", got.RawQuery, want)
	}
}

// starCalls are the two calls that change the star of a song.
var starCalls = []struct {
	endpoint string
	call     func(*subsonicClient, context.Context, credentials, string) error
}{
	{"star", (*subsonicClient).star},
	{"unstar", (*subsonicClient).unstar},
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
			c := newTestSubsonicClient(t, srv.URL)

			// Act
			err := tt.call(c, t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "tr-7")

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
	c := newTestSubsonicClient(t, srv.URL)

	for _, tt := range starCalls {
		t.Run(tt.endpoint, func(t *testing.T) {
			// Act
			err := tt.call(c, t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "tr-7")

			// Assert: the caller learns that the star did not change
			if e, ok := errors.AsType[*subsonicError](err); !ok || e.Code != codeNotFound {
				t.Errorf("error = %v, want Subsonic error code %d", err, codeNotFound)
			}
		})
	}
}

func TestGetKeepsLogin(t *testing.T) {
	// Arrange
	var got url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Query()
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1"}}`)
	}))
	defer srv.Close()
	c := newTestSubsonicClient(t, srv.URL)

	// Act: a parameter with the name of a login parameter
	_, err := c.get(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "ping", url.Values{"u": {"mallory"}})

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got["u"], []string{"bob"}) {
		t.Errorf("u = %q, want only %q", got["u"], "bob")
	}
}

func TestPingErrorOmitsCredentials(t *testing.T) {
	// Arrange: a server that refuses the connection
	srv := httptest.NewServer(nil)
	srv.Close()
	c := newTestSubsonicClient(t, srv.URL)
	creds := credentials{user: "bob", hash: "secret-hash", salt: "secret-salt"}

	// Act
	err := c.ping(t.Context(), creds)

	// Assert
	if err == nil {
		t.Fatal("no error, want one")
	}
	for _, secret := range []string{creds.hash, creds.salt} {
		if strings.Contains(err.Error(), secret) {
			t.Errorf("error %q contains %q", err, secret)
		}
	}
}
