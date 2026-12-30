package subsonic

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"testing"
)

func TestMusicFolders(t *testing.T) {
	tests := []struct {
		name         string
		musicFolders string // the result in the response
		want         []MusicFolder
	}{
		{
			"two music folders",
			`{"musicFolder":[{"id":0,"name":"music"},{"id":1,"name":"Audio Books"}]}`,
			[]MusicFolder{{ID: 0, Name: "music"}, {ID: 1, Name: "Audio Books"}},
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
			c := newTestClient(t, srv.URL)

			// Act
			got, err := c.MusicFolders(t.Context(), testCreds)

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
		want          []Directory
	}{
		{
			// A server can give its first music folder the ID 0.
			"two indexes",
			0,
			`{"ignoredArticles":"","lastModified":0,"index":[` +
				`{"name":"t","artist":[{"id":"al-3","name":"The Clash","albumCount":1},{"id":"al-9","name":"The Cure","albumCount":0}]},` +
				`{"name":"w","artist":[{"id":"al-4","name":"Wire","albumCount":2}]}]}`,
			[]Directory{
				{ID: "al-3", Name: "The Clash", AlbumCount: new(1)},
				{ID: "al-9", Name: "The Cure", AlbumCount: new(0)},
				{ID: "al-4", Name: "Wire", AlbumCount: new(2)},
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
			c := newTestClient(t, srv.URL)

			// Act
			dirs, err := c.MusicFolderDirectories(t.Context(), testCreds, tt.musicFolderID)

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
		wantDirs  []Directory
		wantSongs []Song
	}{
		{
			// The entries are not sorted by kind: isDir decides, not the position.
			"directories and songs",
			`{"id":"al-3","name":"The Clash","child":[` +
				`{"id":"al-5","title":"Give 'Em Enough Rope","isDir":true,"artist":"","coverArt":"al-5","parent":"al-3","mediaType":"album"},` +
				`{"id":"tr-2","title":"Remote Control","isDir":false,"album":"The Clash","albumId":"al-3","artist":"The Clash","artistId":"ar-1",` +
				`"track":2,"duration":215,"contentType":"audio/flac","starred":"2026-12-01T10:00:00Z","parent":"al-3","mediaType":"song"},` +
				`{"id":"al-6","title":"Live","isDir":true,"artist":"","parent":"al-3","mediaType":"album"},` +
				`{"id":"tr-7","title":"other.mp3","isDir":false}]}`,
			[]Directory{{ID: "al-5", Name: "Give 'Em Enough Rope", CoverArt: "al-5"}, {ID: "al-6", Name: "Live"}},
			[]Song{
				{
					ID: "tr-2", Title: "Remote Control", Artist: "The Clash", Album: "The Clash", ArtistID: "ar-1", AlbumID: "al-3",
					Track: 2, Duration: 215, ContentType: "audio/flac", Starred: "2026-12-01T10:00:00Z",
				},
				{ID: "tr-7", Title: "other.mp3"},
			},
		},
		{"empty directory", `{"id":"al-3","name":"The Clash"}`, nil, nil},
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
			c := newTestClient(t, srv.URL)

			// Act
			d, err := c.DirectoryContent(t.Context(), testCreds, "al-3")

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
			if want := (Directory{ID: "al-3", Name: "The Clash"}); d.Directory != want {
				t.Errorf("directory = %+v, want %+v", d.Directory, want)
			}
			if !slices.Equal(d.Directories, tt.wantDirs) {
				t.Errorf("directories = %v, want %v", d.Directories, tt.wantDirs)
			}
			if !slices.Equal(d.Songs, tt.wantSongs) {
				t.Errorf("songs = %+v, want %+v", d.Songs, tt.wantSongs)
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
	c := newTestClient(t, srv.URL)

	// Act
	_, err := c.DirectoryContent(t.Context(), testCreds, "al-3")

	// Assert
	if err == nil {
		t.Error("err = nil, want an error")
	}
}
