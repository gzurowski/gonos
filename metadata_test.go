package main

import (
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/gzurowski/gonos/internal/smapi"
	"github.com/gzurowski/gonos/internal/subsonic"
)

func TestGetMetadataSubsonicError(t *testing.T) {
	// Arrange: the password changed after the login
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"failed","version":"1.16.1","error":{"code":40,"message":"Wrong username or password"}}}`)
	}))
	defer srv.Close()
	s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

	// One ID for each list that gonos reads as a whole.
	for _, id := range []string{"artists", "artist:16", "album:al-1", "albums:random", "genres", "playlists", "playlist:pl-1", "folders", "musicFolder:0", "directory:al-3"} {
		t.Run(id, func(t *testing.T) {
			// Act
			_, err := s.getMetadata(t.Context(), testCreds, id, 0, 100)

			// Assert
			if !errors.Is(err, smapi.ErrLoginUnauthorized) {
				t.Errorf("err = %v, want %v", err, smapi.ErrLoginUnauthorized)
			}
		})
	}
}

func TestGetMetadataRecursiveDirectory(t *testing.T) {
	// Arrange: a directory with a directory and two songs
	var gotID string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotID = r.URL.Query().Get("id")
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","directory":{"id":"al-3","name":"CARNÚN","child":[`+
			`{"id":"al-4","title":"First Album","isDir":true},`+
			`{"id":"tr-8","title":"First Song","isDir":false},`+
			`{"id":"tr-9","title":"Second Song","isDir":false,"album":"CARNÚN","albumId":"al-3","artist":"CARNÚN","artistId":"ar-1",`+
			`"track":2,"duration":215,"contentType":"audio/flac"}]}}}`)
	}))
	defer srv.Close()
	s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

	// Act: the second item only
	resp, err := s.getMetadataRecursive(t.Context(), testCreds, "directory:al-3", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	got, err := xml.Marshal(resp)

	// Assert: the list has the tracks only, so the second item is the second track
	if err != nil {
		t.Fatal(err)
	}
	if gotID != "al-3" {
		t.Errorf("directory ID = %q, want %q", gotID, "al-3")
	}
	want := `<getMetadataResponse xmlns="http://www.sonos.com/Services/1.1"><getMetadataResult>` +
		`<index>1</index><count>1</count><total>2</total>` +
		`<mediaMetadata><id>track:tr-9</id><itemType>track</itemType><title>Second Song</title><mimeType>audio/flac</mimeType>` +
		`<trackMetadata><artistId>artist:ar-1</artistId><artist>CARNÚN</artist><albumId>album:al-3</albumId><album>CARNÚN</album>` +
		`<duration>215</duration><trackNumber>2</trackNumber></trackMetadata>` +
		`<dynamic><property><name>rating</name><value>100</value></property></dynamic>` +
		`</mediaMetadata></getMetadataResult></getMetadataResponse>`
	if string(got) != want {
		t.Errorf("response = %s, want %s", got, want)
	}
}

func TestGetMetadataRecursiveAlbum(t *testing.T) {
	// Arrange
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","album":{"id":"al-1","name":"First Album","song":[`+
			`{"id":"tr-1","title":"First Song"},{"id":"tr-2","title":"Second Song"}]}}}`)
	}))
	defer srv.Close()
	s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}
	want, err := s.getMetadata(t.Context(), testCreds, "album:al-1", 0, 100)
	if err != nil {
		t.Fatal(err)
	}

	// Act
	got, err := s.getMetadataRecursive(t.Context(), testCreds, "album:al-1", 0, 100)

	// Assert: an album has only tracks, so the list is the same as without the flag
	if err != nil {
		t.Fatal(err)
	}
	if got.Result.Count != 2 || !reflect.DeepEqual(got, want) {
		t.Errorf("response = %+v, want %+v", got, want)
	}
}

func TestGetMetadataRecursiveRejects(t *testing.T) {
	// Act: a directory without an ID, on a server without a Subsonic client
	_, err := (&server{}).getMetadataRecursive(t.Context(), subsonic.Credentials{}, "directory:", 0, 100)

	// Assert
	if !errors.Is(err, smapi.ErrItemNotFound) {
		t.Errorf("err = %v, want %v", err, smapi.ErrItemNotFound)
	}
}

func TestGetMetadataRecursiveSubsonicError(t *testing.T) {
	// Arrange: the password changed after the login
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"failed","version":"1.16.1","error":{"code":40,"message":"Wrong username or password"}}}`)
	}))
	defer srv.Close()
	s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

	// Act
	_, err := s.getMetadataRecursive(t.Context(), testCreds, "directory:al-3", 0, 100)

	// Assert
	if !errors.Is(err, smapi.ErrLoginUnauthorized) {
		t.Errorf("err = %v, want %v", err, smapi.ErrLoginUnauthorized)
	}
}

func TestGetMediaMetadata(t *testing.T) {
	// Arrange
	var gotID, gotUser string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotID, gotUser = r.URL.Query().Get("id"), r.URL.Query().Get("u")
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","song":`+
			`{"id":"tr-2","title":"Second Song","album":"First Album","albumId":"al-1","artist":"CARNÚN","artistId":"ar-1",`+
			`"track":2,"duration":215,"contentType":"audio/flac"}}}`)
	}))
	defer srv.Close()
	s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

	// Act
	resp, err := s.getMediaMetadata(t.Context(), testCreds, "track:tr-2")
	if err != nil {
		t.Fatal(err)
	}
	got, err := xml.Marshal(resp)

	// Assert: Subsonic is asked for the song in the ID, as the user in the token
	if err != nil {
		t.Fatal(err)
	}
	if gotID != "tr-2" {
		t.Errorf("song ID = %q, want %q", gotID, "tr-2")
	}
	if gotUser != "bob" {
		t.Errorf("user = %q, want %q", gotUser, "bob")
	}
	want := `<getMediaMetadataResponse xmlns="http://www.sonos.com/Services/1.1"><getMediaMetadataResult>` +
		`<id>track:tr-2</id><itemType>track</itemType><title>Second Song</title><mimeType>audio/flac</mimeType>` +
		`<trackMetadata><artistId>artist:ar-1</artistId><artist>CARNÚN</artist><albumId>album:al-1</albumId><album>First Album</album>` +
		`<duration>215</duration><trackNumber>2</trackNumber></trackMetadata>` +
		`<dynamic><property><name>rating</name><value>100</value></property></dynamic>` +
		`</getMediaMetadataResult></getMediaMetadataResponse>`
	if string(got) != want {
		t.Errorf("response = %s, want %s", got, want)
	}
}

func TestGetMediaMetadataRejects(t *testing.T) {
	tests := []struct {
		name string
		id   string
	}{
		{"no ID", ""},
		{"no prefix", "tr-2"},
		{"track without an ID", "track:"},
		{"prefix in another case", "Track:tr-2"},
		{"album", "album:al-1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			_, err := (&server{}).getMediaMetadata(t.Context(), subsonic.Credentials{}, tt.id)

			// Assert
			if !errors.Is(err, smapi.ErrItemNotFound) {
				t.Errorf("err = %v, want %v", err, smapi.ErrItemNotFound)
			}
		})
	}
}

func TestGetMediaMetadataNotFound(t *testing.T) {
	// Arrange: the answer of Gonic for a song that is not in the library
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"failed","version":"1.16.1","error":{"code":70,"message":"couldn't find a track with that id"}}}`)
	}))
	defer srv.Close()
	s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

	// Act
	_, err := s.getMediaMetadata(t.Context(), testCreds, "track:tr-9")

	// Assert
	if !errors.Is(err, smapi.ErrItemNotFound) {
		t.Errorf("err = %v, want %v", err, smapi.ErrItemNotFound)
	}
}

func TestGetExtendedMetadata(t *testing.T) {
	tests := []struct {
		name   string
		id     string
		result string // what Subsonic answers
		wantID string // the ID that Subsonic is asked for
		want   string // the content of getExtendedMetadataResult
	}{
		{
			name:   "artist",
			id:     "artist:ar-1",
			result: `"artist":{"id":"ar-1","name":"CARNÚN","album":[{"id":"al-1","name":"First Album"}]}`,
			wantID: "ar-1",
			want:   `<mediaCollection><id>artist:ar-1</id><itemType>artist</itemType><title>CARNÚN</title></mediaCollection>`,
		},
		{
			name:   "album",
			id:     "album:al-1",
			result: `"album":{"id":"al-1","name":"First Album","artist":"CARNÚN","artistId":"ar-1","song":[{"id":"tr-1","title":"First Song"}]}`,
			wantID: "al-1",
			want: `<mediaCollection><id>album:al-1</id><itemType>album</itemType><title>First Album</title>` +
				`<artist>CARNÚN</artist><artistId>artist:ar-1</artistId><canPlay>true</canPlay></mediaCollection>`,
		},
		{
			// Gonic sends no artist for an album that has no album artist.
			name:   "album without an artist",
			id:     "album:al-2",
			result: `"album":{"id":"al-2","name":"Second Album","song":[{"id":"tr-4","title":"Fourth Song"}]}`,
			wantID: "al-2",
			want:   `<mediaCollection><id>album:al-2</id><itemType>album</itemType><title>Second Album</title><canPlay>true</canPlay></mediaCollection>`,
		},
		{
			name: "track with a star",
			id:   "track:tr-2",
			result: `"song":{"id":"tr-2","title":"Second Song","album":"First Album","albumId":"al-1","artist":"CARNÚN","artistId":"ar-1",` +
				`"track":2,"duration":215,"contentType":"audio/flac","starred":"2026-11-30T19:05:11Z"}`,
			wantID: "tr-2",
			want: `<mediaMetadata><id>track:tr-2</id><itemType>track</itemType><title>Second Song</title><mimeType>audio/flac</mimeType>` +
				`<trackMetadata><artistId>artist:ar-1</artistId><artist>CARNÚN</artist><albumId>album:al-1</albumId><album>First Album</album>` +
				`<duration>215</duration><trackNumber>2</trackNumber></trackMetadata>` +
				`<dynamic><property><name>rating</name><value>101</value></property></dynamic></mediaMetadata>`,
		},
		{
			name:   "track without an artist",
			id:     "track:tr-3",
			result: `"song":{"id":"tr-3","title":"Third Song","album":"First Album","albumId":"al-1","track":3,"duration":90,"contentType":"audio/mpeg"}`,
			wantID: "tr-3",
			want: `<mediaMetadata><id>track:tr-3</id><itemType>track</itemType><title>Third Song</title><mimeType>audio/mpeg</mimeType>` +
				`<trackMetadata><albumId>album:al-1</albumId><album>First Album</album><duration>90</duration><trackNumber>3</trackNumber></trackMetadata>` +
				`<dynamic><property><name>rating</name><value>100</value></property></dynamic></mediaMetadata>`,
		},
		{
			// Gonic sends the cover of an album for an artist without an image from Last.fm.
			name:   "artist with a cover",
			id:     "artist:ar-2",
			result: `"artist":{"id":"ar-2","name":"IOK-1","coverArt":"al-6","album":[{"id":"al-6","name":"Sixth Album"}]}`,
			wantID: "ar-2",
			want: `<mediaCollection><id>artist:ar-2</id><itemType>artist</itemType><title>IOK-1</title>` +
				`<albumArtURI>https://gonos.example.com/art/sealed(bob,abc,def,al-6)/size/180</albumArtURI></mediaCollection>`,
		},
		{
			name:   "album with a cover",
			id:     "album:al-3",
			result: `"album":{"id":"al-3","name":"Third Album","coverArt":"cover-3","song":[{"id":"tr-5","title":"Fifth Song"}]}`,
			wantID: "al-3",
			want: `<mediaCollection><id>album:al-3</id><itemType>album</itemType><title>Third Album</title><canPlay>true</canPlay>` +
				`<albumArtURI>https://gonos.example.com/art/sealed(bob,abc,def,cover-3)/size/180</albumArtURI></mediaCollection>`,
		},
		{
			name: "track with a cover",
			id:   "track:tr-5",
			result: `"song":{"id":"tr-5","title":"Fifth Song","album":"Third Album","albumId":"al-3","coverArt":"cover-5",` +
				`"track":1,"duration":200,"contentType":"audio/mpeg"}`,
			wantID: "tr-5",
			want: `<mediaMetadata><id>track:tr-5</id><itemType>track</itemType><title>Fifth Song</title><mimeType>audio/mpeg</mimeType>` +
				`<trackMetadata><albumId>album:al-3</albumId><album>Third Album</album><duration>200</duration>` +
				`<albumArtURI>https://gonos.example.com/art/sealed(bob,abc,def,cover-5)/size/180</albumArtURI>` +
				`<trackNumber>1</trackNumber></trackMetadata>` +
				`<dynamic><property><name>rating</name><value>100</value></property></dynamic></mediaMetadata>`,
		},
		{
			name: "directory with tracks",
			id:   "directory:al-4",
			result: `"directory":{"id":"al-4","name":"First Album","child":[{"id":"al-7","title":"Bonus","isDir":true},` +
				`{"id":"tr-8","title":"First Song","isDir":false,"artist":"CARNÚN","artistId":"ar-1"},` +
				`{"id":"tr-9","title":"Second Song","isDir":false,"artist":"IOK-1","artistId":"ar-2"}]}`,
			wantID: "al-4",
			want: `<mediaCollection><id>directory:al-4</id><itemType>album</itemType><title>First Album</title>` +
				`<artist>CARNÚN</artist><artistId>artist:ar-1</artistId><canPlay>true</canPlay></mediaCollection>`,
		},
		{
			name:   "directory without tracks",
			id:     "directory:al-5",
			result: `"directory":{"id":"al-5","name":"Second Album","child":[{"id":"al-7","title":"Disc 1","isDir":true}]}`,
			wantID: "al-5",
			want:   `<mediaCollection><id>directory:al-5</id><itemType>container</itemType><title>Second Album</title></mediaCollection>`,
		},
		{
			// Gonic sends no cover for the directory that it reads.
			name: "directory with the cover of its first track",
			id:   "directory:al-6",
			result: `"directory":{"id":"al-6","name":"Third Album","child":[` +
				`{"id":"tr-10","title":"First Song","isDir":false,"coverArt":"al-6"},{"id":"tr-11","title":"Second Song","isDir":false,"coverArt":"tr-11"}]}`,
			wantID: "al-6",
			want: `<mediaCollection><id>directory:al-6</id><itemType>album</itemType><title>Third Album</title><canPlay>true</canPlay>` +
				`<albumArtURI>https://gonos.example.com/art/sealed(bob,abc,def,al-6)/size/180</albumArtURI></mediaCollection>`,
		},
		{
			name: "directory with a cover of its own",
			id:   "directory:al-7",
			result: `"directory":{"id":"al-7","name":"Fourth Album","coverArt":"cover-7","child":[` +
				`{"id":"tr-12","title":"First Song","isDir":false,"coverArt":"cover-12"}]}`,
			wantID: "al-7",
			want: `<mediaCollection><id>directory:al-7</id><itemType>album</itemType><title>Fourth Album</title><canPlay>true</canPlay>` +
				`<albumArtURI>https://gonos.example.com/art/sealed(bob,abc,def,cover-7)/size/180</albumArtURI></mediaCollection>`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var gotID, gotUser string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotID, gotUser = r.URL.Query().Get("id"), r.URL.Query().Get("u")
				io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1",`+tt.result+`}}`)
			}))
			defer srv.Close()
			s := newTestServer(t, "https://gonos.example.com")
			s.subsonic = newTestSubsonicClient(t, srv.URL)
			s.art = newTestArtSealer(t, 1)

			// Act
			resp, err := s.getExtendedMetadata(t.Context(), testCreds, tt.id)
			if err != nil {
				t.Fatal(err)
			}
			got, err := xml.Marshal(resp)

			// Assert: Subsonic is asked for the item in the ID, as the user in the token
			if err != nil {
				t.Fatal(err)
			}
			if gotID != tt.wantID {
				t.Errorf("Subsonic ID = %q, want %q", gotID, tt.wantID)
			}
			if gotUser != "bob" {
				t.Errorf("user = %q, want %q", gotUser, "bob")
			}
			want := `<getExtendedMetadataResponse xmlns="http://www.sonos.com/Services/1.1"><getExtendedMetadataResult>` +
				tt.want + `</getExtendedMetadataResult></getExtendedMetadataResponse>`
			if got := openSealedCovers(t, s.art, string(got)); got != want {
				t.Errorf("response = %s, want %s", got, want)
			}
		})
	}
}

func TestGetExtendedMetadataNotFound(t *testing.T) {
	// Arrange: the error code of Gonic for an item that is not in the library
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"failed","version":"1.16.1","error":{"code":70,"message":"not found"}}}`)
	}))
	defer srv.Close()
	s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

	for _, id := range []string{"artist:ar-9", "album:al-9", "directory:al-9", "track:tr-9"} {
		t.Run(id, func(t *testing.T) {
			// Act
			_, err := s.getExtendedMetadata(t.Context(), testCreds, id)

			// Assert
			if !errors.Is(err, smapi.ErrItemNotFound) {
				t.Errorf("err = %v, want %v", err, smapi.ErrItemNotFound)
			}
		})
	}
}

func TestGetExtendedMetadataRejects(t *testing.T) {
	tests := []struct {
		name string
		id   string
	}{
		{"no ID", ""},
		{"no prefix", "tr-2"},
		{"artist without an ID", "artist:"},
		{"album without an ID", "album:"},
		{"directory without an ID", "directory:"},
		{"track without an ID", "track:"},
		{"prefix in another case", "Album:al-1"},
		{"menu entry", "artists"},
		{"album list", "albums:newest"},
		{"playlist", "playlist:pl-1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			_, err := (&server{}).getExtendedMetadata(t.Context(), subsonic.Credentials{}, tt.id)

			// Assert
			if !errors.Is(err, smapi.ErrItemNotFound) {
				t.Errorf("err = %v, want %v", err, smapi.ErrItemNotFound)
			}
		})
	}
}
