package main

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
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
			[]artist{{ID: "16", Name: "CARNÚN"}, {ID: "27", Name: "Chi.Otic"}, {ID: "13", Name: "IOK-1"}},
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

func TestArtistAlbums(t *testing.T) {
	// Arrange: an ID that would add a parameter if it were sent unescaped
	const artistID = "16&u=mallory"
	var got *url.URL
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","artist":{"id":"16","name":"CARNÚN","albumCount":2,"album":[`+
			`{"id":"al-2","name":"Second Album","artist":"CARNÚN","year":2012},{"id":"al-1","name":"First Album"}]}}}`)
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
	want := []album{{ID: "al-2", Name: "Second Album"}, {ID: "al-1", Name: "First Album"}}
	if !slices.Equal(albums, want) {
		t.Errorf("albums = %v, want %v", albums, want)
	}
}

func TestAlbumSongs(t *testing.T) {
	// Arrange
	var got *url.URL
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","album":{"id":"al-1","name":"First Album","songCount":2,"song":[`+
			`{"id":"tr-1","title":"First Song","isDir":false,"album":"First Album","artist":"CARNÚN","track":1,"duration":103,"suffix":"mp3","contentType":"audio/mpeg"},`+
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
		{ID: "tr-1", Title: "First Song", Artist: "CARNÚN", Album: "First Album", Track: 1, Duration: 103, ContentType: "audio/mpeg"},
		{ID: "tr-2", Title: "Second Song"},
	}
	if !slices.Equal(songs, want) {
		t.Errorf("songs = %+v, want %+v", songs, want)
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
