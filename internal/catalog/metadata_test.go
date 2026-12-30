package catalog

import (
	"context"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gzurowski/gonos/internal/smapi"
	"github.com/gzurowski/gonos/internal/subsonic"
	"github.com/gzurowski/gonos/internal/subsonic/subsonictest"
)

// Two calls exceed the page timeout even though each call finishes in time.
func newSlowCatalog(t *testing.T, response string) *Catalog {
	t.Helper()
	srv := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
			return
		case <-time.After(2 * subsonic.RequestTimeout / 3):
			io.WriteString(w, response)
		}
	}))
	base := &url.URL{Scheme: "http", Host: "subsonic.test"}
	client := subsonic.NewClientWithTransport(base, srv.Client().Transport.(*http.Transport))
	return New(client, subsonic.Credentials{}, testArtURI)
}

func TestGetMetadataTimeout(t *testing.T) {
	tests := []struct {
		id       string
		response string
		wantErr  error
		want     []smapi.MediaCollection
	}{
		{
			id:       "albums:newest",
			response: subsonictest.AlbumListJSON(0, 1),
			wantErr:  context.DeadlineExceeded,
		},
		{
			id:       "folders",
			response: `{"subsonic-response":{"status":"ok","musicFolders":{"musicFolder":[{"id":1,"name":"Music"}]}}}`,
			wantErr:  context.DeadlineExceeded,
		},
		{
			// A full page is followed by the call for the next page.
			id:       "years",
			response: subsonictest.AlbumListJSON(0, 500),
			wantErr:  context.DeadlineExceeded,
		},
		{
			// A child lookup is optional. The directory stays a container.
			id:       "directory:parent",
			response: `{"subsonic-response":{"status":"ok","directory":{"id":"parent","child":[{"id":"child","isDir":true,"title":"Music"}]}}}`,
			want:     []smapi.MediaCollection{{ID: "directory:child", ItemType: smapi.ItemContainer, Title: "Music"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				c := newSlowCatalog(t, tt.response)

				// Act
				start := time.Now()
				resp, err := c.GetMetadata(t.Context(), tt.id, 0, 1)

				// Assert
				if elapsed := time.Since(start); elapsed != subsonic.RequestTimeout {
					t.Errorf("elapsed = %v, want %v", elapsed, subsonic.RequestTimeout)
				}
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("error = %v, want %v", err, tt.wantErr)
				}
				if got := resp.Result.Collections; !reflect.DeepEqual(got, tt.want) {
					t.Errorf("collections = %+v, want %+v", got, tt.want)
				}
			})
		})
	}
}

func TestGetMetadataSubsonicError(t *testing.T) {
	// Arrange: the password changed after the login
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"failed","version":"1.16.1","error":{"code":40,"message":"Wrong username or password"}}}`)
	}))
	defer srv.Close()
	c := newTestCatalog(t, srv.URL)

	// One ID for each list that gonos reads as a whole.
	for _, id := range []string{"artists", "artist:16", "album:al-1", "albums:random", "genres", "playlists", "playlist:pl-1", "folders", "musicFolder:0", "directory:al-3"} {
		t.Run(id, func(t *testing.T) {
			// Act
			_, err := c.GetMetadata(t.Context(), id, 0, 100)

			// Assert
			assertSubsonicError(t, err, subsonic.CodeWrongCredentials)
		})
	}
}

func TestGetMetadataRecursiveDirectory(t *testing.T) {
	// Arrange: a directory with a directory and two songs
	var gotID string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotID = r.URL.Query().Get("id")
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","directory":{"id":"al-3","name":"The Clash","child":[`+
			`{"id":"al-4","title":"Give 'Em Enough Rope","isDir":true},`+
			`{"id":"tr-8","title":"Janie Jones","isDir":false},`+
			`{"id":"tr-9","title":"Remote Control","isDir":false,"album":"The Clash","albumId":"al-3","artist":"The Clash","artistId":"ar-1",`+
			`"track":2,"duration":215,"contentType":"audio/flac"}]}}}`)
	}))
	defer srv.Close()
	c := newTestCatalog(t, srv.URL)

	// Act: the second item only
	resp, err := c.GetMetadataRecursive(t.Context(), "directory:al-3", 1, 1)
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
		`<mediaMetadata><id>track:tr-9</id><itemType>track</itemType><title>Remote Control</title><mimeType>audio/flac</mimeType>` +
		`<trackMetadata><artistId>artist:ar-1</artistId><artist>The Clash</artist><albumId>album:al-3</albumId><album>The Clash</album>` +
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
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","album":{"id":"al-1","name":"Give 'Em Enough Rope","song":[`+
			`{"id":"tr-1","title":"Safe European Home"},{"id":"tr-2","title":"English Civil War"}]}}}`)
	}))
	defer srv.Close()
	c := newTestCatalog(t, srv.URL)
	want, err := c.GetMetadata(t.Context(), "album:al-1", 0, 100)
	if err != nil {
		t.Fatal(err)
	}

	// Act
	got, err := c.GetMetadataRecursive(t.Context(), "album:al-1", 0, 100)

	// Assert: an album has only tracks, so the list is the same as without the flag
	if err != nil {
		t.Fatal(err)
	}
	if got.Result.Count != 2 || !reflect.DeepEqual(got, want) {
		t.Errorf("response = %+v, want %+v", got, want)
	}
}

func TestGetMetadataRecursiveRejects(t *testing.T) {
	// Act
	_, err := new(Catalog).GetMetadataRecursive(t.Context(), "directory:", 0, 100)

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
	c := newTestCatalog(t, srv.URL)

	// Act
	_, err := c.GetMetadataRecursive(t.Context(), "directory:al-3", 0, 100)

	// Assert
	assertSubsonicError(t, err, subsonic.CodeWrongCredentials)
}

func TestGetMediaMetadata(t *testing.T) {
	// Arrange
	var gotID, gotUser string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotID, gotUser = r.URL.Query().Get("id"), r.URL.Query().Get("u")
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","song":`+
			`{"id":"tr-2","title":"English Civil War","album":"Give 'Em Enough Rope","albumId":"al-1","artist":"The Clash","artistId":"ar-1",`+
			`"track":2,"duration":215,"contentType":"audio/flac"}}}`)
	}))
	defer srv.Close()
	c := newTestCatalog(t, srv.URL)

	// Act
	resp, err := c.GetMediaMetadata(t.Context(), "track:tr-2")
	if err != nil {
		t.Fatal(err)
	}
	got, err := xml.Marshal(resp)

	// Assert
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
		`<id>track:tr-2</id><itemType>track</itemType><title>English Civil War</title><mimeType>audio/flac</mimeType>` +
		`<trackMetadata><artistId>artist:ar-1</artistId><artist>The Clash</artist><albumId>album:al-1</albumId><album>Give &#39;Em Enough Rope</album>` +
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
			_, err := new(Catalog).GetMediaMetadata(t.Context(), tt.id)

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
	c := newTestCatalog(t, srv.URL)

	// Act
	_, err := c.GetMediaMetadata(t.Context(), "track:tr-9")

	// Assert
	assertSubsonicError(t, err, subsonic.CodeNotFound)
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
			result: `"artist":{"id":"ar-1","name":"The Clash","album":[{"id":"al-1","name":"Give 'Em Enough Rope"}]}`,
			wantID: "ar-1",
			want:   `<mediaCollection><id>artist:ar-1</id><itemType>artist</itemType><title>The Clash</title></mediaCollection>`,
		},
		{
			name:   "album",
			id:     "album:al-1",
			result: `"album":{"id":"al-1","name":"Give 'Em Enough Rope","artist":"The Clash","artistId":"ar-1","song":[{"id":"tr-1","title":"Safe European Home"}]}`,
			wantID: "al-1",
			want: `<mediaCollection><id>album:al-1</id><itemType>album</itemType><title>Give &#39;Em Enough Rope</title>` +
				`<artist>The Clash</artist><artistId>artist:ar-1</artistId><canPlay>true</canPlay></mediaCollection>`,
		},
		{
			// Gonic sends no artist for an album that has no album artist.
			name:   "album without an artist",
			id:     "album:al-2",
			result: `"album":{"id":"al-2","name":"Sandinista!","song":[{"id":"tr-4","title":"The Magnificent Seven"}]}`,
			wantID: "al-2",
			want:   `<mediaCollection><id>album:al-2</id><itemType>album</itemType><title>Sandinista!</title><canPlay>true</canPlay></mediaCollection>`,
		},
		{
			name: "track with a star",
			id:   "track:tr-2",
			result: `"song":{"id":"tr-2","title":"English Civil War","album":"Give 'Em Enough Rope","albumId":"al-1","artist":"The Clash","artistId":"ar-1",` +
				`"track":2,"duration":215,"contentType":"audio/flac","starred":"2026-11-30T19:05:11Z"}`,
			wantID: "tr-2",
			want: `<mediaMetadata><id>track:tr-2</id><itemType>track</itemType><title>English Civil War</title><mimeType>audio/flac</mimeType>` +
				`<trackMetadata><artistId>artist:ar-1</artistId><artist>The Clash</artist><albumId>album:al-1</albumId><album>Give &#39;Em Enough Rope</album>` +
				`<duration>215</duration><trackNumber>2</trackNumber></trackMetadata>` +
				`<dynamic><property><name>rating</name><value>101</value></property></dynamic></mediaMetadata>`,
		},
		{
			name:   "track without an artist",
			id:     "track:tr-3",
			result: `"song":{"id":"tr-3","title":"Tommy Gun","album":"Give 'Em Enough Rope","albumId":"al-1","track":3,"duration":90,"contentType":"audio/mpeg"}`,
			wantID: "tr-3",
			want: `<mediaMetadata><id>track:tr-3</id><itemType>track</itemType><title>Tommy Gun</title><mimeType>audio/mpeg</mimeType>` +
				`<trackMetadata><albumId>album:al-1</albumId><album>Give &#39;Em Enough Rope</album><duration>90</duration><trackNumber>3</trackNumber></trackMetadata>` +
				`<dynamic><property><name>rating</name><value>100</value></property></dynamic></mediaMetadata>`,
		},
		{
			// Gonic sends the cover of an album for an artist without an image from Last.fm.
			name:   "artist with a cover",
			id:     "artist:ar-2",
			result: `"artist":{"id":"ar-2","name":"Wire","coverArt":"al-6","album":[{"id":"al-6","name":"Pink Flag"}]}`,
			wantID: "ar-2",
			want: `<mediaCollection><id>artist:ar-2</id><itemType>artist</itemType><title>Wire</title>` +
				`<albumArtURI>https://art.example.com/bob/al-6</albumArtURI></mediaCollection>`,
		},
		{
			name:   "album with a cover",
			id:     "album:al-3",
			result: `"album":{"id":"al-3","name":"Combat Rock","coverArt":"cover-3","song":[{"id":"tr-5","title":"Know Your Rights"}]}`,
			wantID: "al-3",
			want: `<mediaCollection><id>album:al-3</id><itemType>album</itemType><title>Combat Rock</title><canPlay>true</canPlay>` +
				`<albumArtURI>https://art.example.com/bob/cover-3</albumArtURI></mediaCollection>`,
		},
		{
			name: "track with a cover",
			id:   "track:tr-5",
			result: `"song":{"id":"tr-5","title":"Know Your Rights","album":"Combat Rock","albumId":"al-3","coverArt":"cover-5",` +
				`"track":1,"duration":200,"contentType":"audio/mpeg"}`,
			wantID: "tr-5",
			want: `<mediaMetadata><id>track:tr-5</id><itemType>track</itemType><title>Know Your Rights</title><mimeType>audio/mpeg</mimeType>` +
				`<trackMetadata><albumId>album:al-3</albumId><album>Combat Rock</album><duration>200</duration>` +
				`<albumArtURI>https://art.example.com/bob/cover-5</albumArtURI>` +
				`<trackNumber>1</trackNumber></trackMetadata>` +
				`<dynamic><property><name>rating</name><value>100</value></property></dynamic></mediaMetadata>`,
		},
		{
			name: "directory with tracks",
			id:   "directory:al-4",
			result: `"directory":{"id":"al-4","name":"Give 'Em Enough Rope","child":[{"id":"al-7","title":"Bonus","isDir":true},` +
				`{"id":"tr-8","title":"Safe European Home","isDir":false,"artist":"The Clash","artistId":"ar-1"},` +
				`{"id":"tr-9","title":"English Civil War","isDir":false,"artist":"Wire","artistId":"ar-2"}]}`,
			wantID: "al-4",
			want: `<mediaCollection><id>directory:al-4</id><itemType>album</itemType><title>Give &#39;Em Enough Rope</title>` +
				`<artist>The Clash</artist><artistId>artist:ar-1</artistId><canPlay>true</canPlay></mediaCollection>`,
		},
		{
			name:   "directory without tracks",
			id:     "directory:al-5",
			result: `"directory":{"id":"al-5","name":"Sandinista!","child":[{"id":"al-7","title":"Disc 1","isDir":true}]}`,
			wantID: "al-5",
			want:   `<mediaCollection><id>directory:al-5</id><itemType>container</itemType><title>Sandinista!</title></mediaCollection>`,
		},
		{
			// Gonic sends no cover for the directory that it reads.
			name: "directory with the cover of its first track",
			id:   "directory:al-6",
			result: `"directory":{"id":"al-6","name":"Combat Rock","child":[` +
				`{"id":"tr-10","title":"Know Your Rights","isDir":false,"coverArt":"al-6"},{"id":"tr-11","title":"Car Jamming","isDir":false,"coverArt":"tr-11"}]}`,
			wantID: "al-6",
			want: `<mediaCollection><id>directory:al-6</id><itemType>album</itemType><title>Combat Rock</title><canPlay>true</canPlay>` +
				`<albumArtURI>https://art.example.com/bob/al-6</albumArtURI></mediaCollection>`,
		},
		{
			name: "directory with a cover of its own",
			id:   "directory:al-7",
			result: `"directory":{"id":"al-7","name":"Cut the Crap","coverArt":"cover-7","child":[` +
				`{"id":"tr-12","title":"Dictator","isDir":false,"coverArt":"cover-12"}]}`,
			wantID: "al-7",
			want: `<mediaCollection><id>directory:al-7</id><itemType>album</itemType><title>Cut the Crap</title><canPlay>true</canPlay>` +
				`<albumArtURI>https://art.example.com/bob/cover-7</albumArtURI></mediaCollection>`,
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
			c := newTestCatalog(t, srv.URL)

			// Act
			resp, err := c.GetExtendedMetadata(t.Context(), tt.id)
			if err != nil {
				t.Fatal(err)
			}
			got, err := xml.Marshal(resp)

			// Assert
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
			if string(got) != want {
				t.Errorf("response = %s, want %s", got, want)
			}
		})
	}
}

func TestGetExtendedMetadataRootMenu(t *testing.T) {
	for _, entry := range rootMenu {
		t.Run(entry.ID, func(t *testing.T) {
			// Act: the catalog has no client, so a Subsonic call would panic
			resp, err := new(Catalog).GetExtendedMetadata(t.Context(), entry.ID)

			// Assert
			if err != nil {
				t.Fatal(err)
			}
			if got := resp.Result.Collection; got == nil || *got != entry {
				t.Errorf("collection = %+v, want %+v", got, entry)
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
	c := newTestCatalog(t, srv.URL)

	for _, id := range []string{"artist:ar-9", "album:al-9", "directory:al-9", "track:tr-9"} {
		t.Run(id, func(t *testing.T) {
			// Act
			_, err := c.GetExtendedMetadata(t.Context(), id)

			// Assert
			assertSubsonicError(t, err, subsonic.CodeNotFound)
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
		{"root menu itself", "root"},
		{"unknown album list", "albums:byYear"},
		{"playlist", "playlist:pl-1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			_, err := new(Catalog).GetExtendedMetadata(t.Context(), tt.id)

			// Assert
			if !errors.Is(err, smapi.ErrItemNotFound) {
				t.Errorf("err = %v, want %v", err, smapi.ErrItemNotFound)
			}
		})
	}
}
