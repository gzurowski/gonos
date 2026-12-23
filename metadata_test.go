package main

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/gzurowski/gonos/internal/smapi"
)

func TestGetMetadataRoot(t *testing.T) {
	// Arrange: the root menu needs no Subsonic server
	s := &server{}

	// Act: the first two entries of the root menu
	resp, err := s.getMetadata(t.Context(), credentials{}, "root", 0, 2)
	if err != nil {
		t.Fatal(err)
	}
	got, err := xml.Marshal(resp)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	want := `<getMetadataResponse xmlns="http://www.sonos.com/Services/1.1"><getMetadataResult>` +
		`<index>0</index><count>2</count><total>` + strconv.Itoa(len(rootMenu)) + `</total>` +
		`<mediaCollection><id>artists</id><itemType>container</itemType><title>Artists</title></mediaCollection>` +
		`<mediaCollection><id>albums:alphabeticalByName</id><itemType>albumList</itemType><title>Albums</title></mediaCollection>` +
		`</getMetadataResult></getMetadataResponse>`
	if string(got) != want {
		t.Errorf("response = %s, want %s", got, want)
	}
}

func TestGetMetadataRejects(t *testing.T) {
	tests := []struct {
		name string
		id   string
	}{
		{"no ID", ""},
		{"unknown ID", "nothing"},
		{"root in another case", "Root"},
		{"artist without an ID", "artist:"},
		{"album without an ID", "album:"},
		{"album list without a type", "albums:"},
		{"album list type that is not offered", "albums:alphabeticalByArtist"},
		{"album list type that needs more parameters", "albums:byGenre"},
		{"album list type in another case", "albums:Newest"},
		{"genre without a name", "genre:"},
		{"playlist without an ID", "playlist:"},
		{"music folder without a number", "musicFolder:"},
		{"music folder with an ID that is not a number", "musicFolder:al-3"},
		{"number without a prefix", "1"},
		{"directory without an ID", "directory:"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			_, err := (&server{}).getMetadata(t.Context(), credentials{}, tt.id, 0, 100)

			// Assert
			if !errors.Is(err, smapi.ErrItemNotFound) {
				t.Errorf("err = %v, want %v", err, smapi.ErrItemNotFound)
			}
		})
	}
}

func TestGetMetadataArtists(t *testing.T) {
	// Arrange
	var gotUser string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUser = r.URL.Query().Get("u")
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","artists":{"index":[`+
			`{"name":"C","artist":[{"id":"16","name":"CARNÚN"},{"id":"27","name":"Chi.Otic"}]},`+
			`{"name":"I","artist":[{"id":"13","name":"IOK-1"}]}]}}}`)
	}))
	defer srv.Close()
	s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

	// Act: the second artist only
	resp, err := s.getMetadata(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "artists", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	got, err := xml.Marshal(resp)

	// Assert: Subsonic is asked as the user in the token
	if err != nil {
		t.Fatal(err)
	}
	if gotUser != "bob" {
		t.Errorf("user = %q, want %q", gotUser, "bob")
	}
	want := `<getMetadataResponse xmlns="http://www.sonos.com/Services/1.1"><getMetadataResult>` +
		`<index>1</index><count>1</count><total>3</total>` +
		`<mediaCollection><id>artist:27</id><itemType>artist</itemType><title>Chi.Otic</title></mediaCollection>` +
		`</getMetadataResult></getMetadataResponse>`
	if string(got) != want {
		t.Errorf("response = %s, want %s", got, want)
	}
}

func TestGetMetadataArtistAlbums(t *testing.T) {
	// Arrange
	var gotID string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotID = r.URL.Query().Get("id")
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","artist":{"id":"16","name":"CARNÚN","album":[`+
			`{"id":"al-2","name":"Second Album"},{"id":"al-1","name":"First Album","artist":"CARNÚN","artistId":"16"}]}}}`)
	}))
	defer srv.Close()
	s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

	// Act: the second album only
	resp, err := s.getMetadata(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "artist:16", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	got, err := xml.Marshal(resp)

	// Assert: Subsonic is asked for the artist in the ID
	if err != nil {
		t.Fatal(err)
	}
	if gotID != "16" {
		t.Errorf("artist ID = %q, want %q", gotID, "16")
	}
	want := `<getMetadataResponse xmlns="http://www.sonos.com/Services/1.1"><getMetadataResult>` +
		`<index>1</index><count>1</count><total>2</total>` +
		`<mediaCollection><id>album:al-1</id><itemType>album</itemType><title>First Album</title>` +
		`<artist>CARNÚN</artist><artistId>artist:16</artistId><canPlay>true</canPlay></mediaCollection>` +
		`</getMetadataResult></getMetadataResponse>`
	if string(got) != want {
		t.Errorf("response = %s, want %s", got, want)
	}
}

func TestGetMetadataAlbumTracks(t *testing.T) {
	// Arrange
	var gotID string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotID = r.URL.Query().Get("id")
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","album":{"id":"al-1","name":"First Album","song":[`+
			`{"id":"tr-1","title":"First Song"},`+
			`{"id":"tr-2","title":"Second Song","album":"First Album","albumId":"al-1","artist":"CARNÚN","artistId":"ar-1",`+
			`"track":2,"duration":215,"contentType":"audio/flac"}]}}}`)
	}))
	defer srv.Close()
	s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

	// Act: the second track only
	resp, err := s.getMetadata(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "album:al-1", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	got, err := xml.Marshal(resp)

	// Assert: Subsonic is asked for the album in the ID
	if err != nil {
		t.Fatal(err)
	}
	if gotID != "al-1" {
		t.Errorf("album ID = %q, want %q", gotID, "al-1")
	}
	want := `<getMetadataResponse xmlns="http://www.sonos.com/Services/1.1"><getMetadataResult>` +
		`<index>1</index><count>1</count><total>2</total>` +
		`<mediaMetadata><id>track:tr-2</id><itemType>track</itemType><title>Second Song</title><mimeType>audio/flac</mimeType>` +
		`<trackMetadata><artistId>artist:ar-1</artistId><artist>CARNÚN</artist><albumId>album:al-1</albumId><album>First Album</album>` +
		`<duration>215</duration><trackNumber>2</trackNumber></trackMetadata>` +
		`<dynamic><property><name>rating</name><value>100</value></property></dynamic>` +
		`</mediaMetadata></getMetadataResult></getMetadataResponse>`
	if string(got) != want {
		t.Errorf("response = %s, want %s", got, want)
	}
}

func TestGetMetadataAlbumList(t *testing.T) {
	// Arrange
	fake := &fakeAlbumList{albums: 3}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

	// Act: the second album only
	resp, err := s.getMetadata(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "albums:newest", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	got, err := xml.Marshal(resp)

	// Assert: every call asks for the list type in the ID
	if err != nil {
		t.Fatal(err)
	}
	for _, query := range fake.calls {
		if listType := query.Get("type"); listType != "newest" {
			t.Errorf("type = %q, want %q", listType, "newest")
		}
	}
	want := `<getMetadataResponse xmlns="http://www.sonos.com/Services/1.1"><getMetadataResult>` +
		`<index>1</index><count>1</count><total>3</total>` +
		`<mediaCollection><id>album:al-1</id><itemType>album</itemType><title>Album 1</title><canPlay>true</canPlay></mediaCollection>` +
		`</getMetadataResult></getMetadataResponse>`
	if string(got) != want {
		t.Errorf("response = %s, want %s", got, want)
	}
}

func TestGetMetadataAlbumListPages(t *testing.T) {
	tests := []struct {
		name      string
		albums    int // in the list on the server
		index     int
		count     int
		wantIndex int
		wantCount int
		wantTotal int
		wantFirst string // size and offset of the first call
		maxCalls  int
	}{
		// A full page does not show the end of the list: up to 20 calls find it.
		{"first page", 250, 0, 100, 0, 100, 250, "100 from 0", 21},
		{"later page", 250, 100, 50, 100, 50, 250, "50 from 100", 21},
		{"list ends with the page", 250, 150, 100, 150, 100, 250, "100 from 150", 21},
		// A page that is not full shows the end of the list.
		{"last page, not full", 250, 200, 100, 200, 50, 250, "100 from 200", 1},
		{"empty list", 0, 0, 100, 0, 0, 0, "100 from 0", 1},
		// The end is before the index: 9 calls find it in a range of 400.
		{"index past the end", 250, 400, 100, 400, 0, 250, "100 from 400", 10},
		{"negative index", 250, -1, 100, 0, 100, 250, "100 from 0", 21},
		{"count over the largest page", 250, 0, 500, 0, 100, 250, "100 from 0", 21},
		// No call for the page: the search starts in the middle of the range.
		{"count zero", 250, 0, 0, 0, 0, 250, "1 from 500000", 20},
		{"negative count", 250, 0, -1, 0, 0, 250, "1 from 500000", 20},
		// The response repeats the index of the request, as the Sonos docs ask.
		{"largest index and count", 250, math.MaxInt, math.MaxInt, math.MaxInt, 0, 250, "1 from 500000", 20},
		// gonos shows no album past maxAlbumListSize, even if the server has more.
		{"page across the limit", maxAlbumListSize + 50, maxAlbumListSize - 50, 100, maxAlbumListSize - 50, 50, maxAlbumListSize, "50 from 999950", 1},
		{"index past the limit", maxAlbumListSize + 50, maxAlbumListSize + 1, 100, maxAlbumListSize + 1, 0, maxAlbumListSize, "1 from 500000", 20},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			fake := &fakeAlbumList{albums: tt.albums}
			srv := httptest.NewServer(fake)
			defer srv.Close()
			s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

			// Act
			resp, err := s.getMetadata(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "albums:starred", tt.index, tt.count)

			// Assert
			if err != nil {
				t.Fatal(err)
			}
			got := resp.Result
			if got.Index != tt.wantIndex || got.Count != tt.wantCount || got.Total != tt.wantTotal {
				t.Errorf("index, count, total = %d, %d, %d, want %d, %d, %d", got.Index, got.Count, got.Total, tt.wantIndex, tt.wantCount, tt.wantTotal)
			}
			want := make([]mediaCollection, tt.wantCount)
			for i := range want {
				n := strconv.Itoa(tt.wantIndex + i)
				want[i] = mediaCollection{ID: "album:al-" + n, ItemType: itemAlbum, Title: "Album " + n, CanPlay: true}
			}
			if !slices.Equal(got.Collections, want) {
				t.Errorf("got %d albums, want the %d from %d on in the order of the list", len(got.Collections), tt.wantCount, tt.wantIndex)
			}
			if len(fake.calls) == 0 || len(fake.calls) > tt.maxCalls {
				t.Fatalf("%d calls, want 1 to %d", len(fake.calls), tt.maxCalls)
			}
			if first := fake.calls[0].Get("size") + " from " + fake.calls[0].Get("offset"); first != tt.wantFirst {
				t.Errorf("first call = %q, want %q", first, tt.wantFirst)
			}
			for _, query := range fake.calls {
				if listType := query.Get("type"); listType != "starred" {
					t.Errorf("type = %q, want %q", listType, "starred")
				}
			}
		})
	}
}

func TestGetMetadataAlbumListError(t *testing.T) {
	tests := []struct {
		name     string
		failCall int // the call that Subsonic rejects
	}{
		{"call for the page", 1},
		{"call for the total", 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange: a list that goes on after every page
			calls := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls++
				if calls == tt.failCall {
					io.WriteString(w, `{"subsonic-response":{"status":"failed","version":"1.16.1","error":{"code":40,"message":"Wrong username or password"}}}`)
					return
				}
				io.WriteString(w, albumListJSON(0, 1))
			}))
			defer srv.Close()
			s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

			// Act
			_, err := s.getMetadata(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "albums:newest", 0, 1)

			// Assert
			if !errors.Is(err, smapi.ErrLoginUnauthorized) {
				t.Errorf("err = %v, want %v", err, smapi.ErrLoginUnauthorized)
			}
		})
	}
}

func TestGetMetadataRandomAlbums(t *testing.T) {
	tests := []struct {
		name      string
		albums    int // in the library
		index     int
		count     int
		wantCount int
		wantTotal int
	}{
		{"whole list", 250, 0, 100, 100, 100},
		{"second half", 250, 50, 50, 50, 100},
		{"small library", 37, 0, 100, 37, 37},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			fake := &fakeAlbumList{albums: tt.albums}
			srv := httptest.NewServer(fake)
			defer srv.Close()
			s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

			// Act
			resp, err := s.getMetadata(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "albums:random", tt.index, tt.count)

			// Assert: one call for the largest page, whatever the request asks for
			if err != nil {
				t.Fatal(err)
			}
			got := resp.Result
			if got.Index != tt.index || got.Count != tt.wantCount || got.Total != tt.wantTotal {
				t.Errorf("index, count, total = %d, %d, %d, want %d, %d, %d", got.Index, got.Count, got.Total, tt.index, tt.wantCount, tt.wantTotal)
			}
			if len(got.Collections) != tt.wantCount {
				t.Errorf("got %d albums, want %d", len(got.Collections), tt.wantCount)
			}
			if len(fake.calls) != 1 {
				t.Fatalf("%d calls, want 1", len(fake.calls))
			}
			query := fake.calls[0]
			if listType, size, offset := query.Get("type"), query.Get("size"), query.Get("offset"); listType != "random" || size != "100" || offset != "0" {
				t.Errorf("call for %s albums from %s of the type %q, want 100 from 0 of the type %q", size, offset, listType, "random")
			}
		})
	}
}

func TestGetMetadataGenres(t *testing.T) {
	// Arrange
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","genres":{"genre":[`+
			`{"songCount":40,"albumCount":4,"value":"Ambient"},`+
			`{"songCount":25,"albumCount":2,"value":"Hip-Hop/Rap"},`+
			`{"songCount":9,"albumCount":1,"value":"Rock"}]}}}`)
	}))
	defer srv.Close()
	s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

	// Act: the second genre only
	resp, err := s.getMetadata(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "genres", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	got, err := xml.Marshal(resp)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	want := `<getMetadataResponse xmlns="http://www.sonos.com/Services/1.1"><getMetadataResult>` +
		`<index>1</index><count>1</count><total>3</total>` +
		`<mediaCollection><id>genre:Hip-Hop/Rap</id><itemType>albumList</itemType><title>Hip-Hop/Rap</title></mediaCollection>` +
		`</getMetadataResult></getMetadataResponse>`
	if string(got) != want {
		t.Errorf("response = %s, want %s", got, want)
	}
}

func TestGetMetadataGenreItems(t *testing.T) {
	// The longest name that fits into an ID.
	longName := strings.Repeat("x", maxIDLength-len("genre:"))
	tests := []struct {
		name   string
		genres []genre  // in the order of the server
		want   []string // IDs
	}{
		{"sorted by name, without regard to case", []genre{{"Rock", 1}, {"ambient", 1}, {"Blues", 1}}, []string{"genre:ambient", "genre:Blues", "genre:Rock"}},
		{"genre without albums", []genre{{"Live", 0}, {"Rock", 2}}, []string{"genre:Rock"}},
		{"negative album count", []genre{{"Live", -1}, {"Rock", 2}}, []string{"genre:Rock"}},
		{"genre without a name", []genre{{"", 3}, {"Rock", 2}}, []string{"genre:Rock"}},
		{"longest ID", []genre{{longName, 1}}, []string{"genre:" + longName}},
		{"ID over the limit", []genre{{longName + "x", 1}, {"Rock", 2}}, []string{"genre:Rock"}},
		// 62 characters, but 124 bytes.
		{"limit counts bytes", []genre{{strings.Repeat("é", 62), 1}}, nil},
		{"no genres", nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			body, err := json.Marshal(tt.genres)
			if err != nil {
				t.Fatal(err)
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","genres":{"genre":`+string(body)+`}}}`)
			}))
			defer srv.Close()
			s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

			// Act
			resp, err := s.getMetadata(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "genres", 0, 100)

			// Assert
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, item := range resp.Result.Collections {
				got = append(got, item.ID)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("IDs = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestGetMetadataGenreAlbums(t *testing.T) {
	// Arrange: a genre with a name that a URL must escape, and the list of genres that Sonos gets
	fake := &fakeAlbumList{albums: 3}
	mux := http.NewServeMux()
	mux.Handle("/rest/getAlbumList2", fake)
	mux.HandleFunc("/rest/getGenres", func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","genres":{"genre":[`+
			`{"songCount":25,"albumCount":3,"value":"Drum & Bass"}]}}}`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}
	creds := credentials{user: "bob", hash: "abc", salt: "def"}
	genres, err := s.getMetadata(t.Context(), creds, "genres", 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(genres.Result.Collections) != 1 {
		t.Fatalf("%d genres, want 1", len(genres.Result.Collections))
	}

	// Act: open the genre with the ID from the list, for its second album only
	resp, err := s.getMetadata(t.Context(), creds, genres.Result.Collections[0].ID, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	got, err := xml.Marshal(resp)

	// Assert: the call for the page and the calls for the total name the genre
	if err != nil {
		t.Fatal(err)
	}
	for _, query := range fake.calls {
		if listType, genre := query.Get("type"), query.Get("genre"); listType != "byGenre" || genre != "Drum & Bass" {
			t.Errorf("call for the type %q and the genre %q, want %q and %q", listType, genre, "byGenre", "Drum & Bass")
		}
	}
	want := `<getMetadataResponse xmlns="http://www.sonos.com/Services/1.1"><getMetadataResult>` +
		`<index>1</index><count>1</count><total>3</total>` +
		`<mediaCollection><id>album:al-1</id><itemType>album</itemType><title>Album 1</title><canPlay>true</canPlay></mediaCollection>` +
		`</getMetadataResult></getMetadataResponse>`
	if string(got) != want {
		t.Errorf("response = %s, want %s", got, want)
	}
}

func TestGetMetadataPlaylists(t *testing.T) {
	// Arrange
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","playlists":{"playlist":[`+
			`{"id":"pl-1","name":"Road Trip","songCount":12},`+
			`{"id":"pl-2","name":"Late Night","songCount":7,"coverArt":"pl-2"}]}}}`)
	}))
	defer srv.Close()
	s := newTestServer(t, "https://gonos.example.com")
	s.subsonic = newTestSubsonicClient(t, srv.URL)
	s.art = newTestArtSealer(t, 1)

	// Act: the second playlist only
	resp, err := s.getMetadata(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "playlists", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	got, err := xml.Marshal(resp)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	want := `<getMetadataResponse xmlns="http://www.sonos.com/Services/1.1"><getMetadataResult>` +
		`<index>1</index><count>1</count><total>2</total>` +
		`<mediaCollection><id>playlist:pl-2</id><itemType>playlist</itemType><title>Late Night</title><canPlay>true</canPlay>` +
		`<albumArtURI>https://gonos.example.com/art/sealed(bob,abc,def,pl-2)/size/180</albumArtURI></mediaCollection>` +
		`</getMetadataResult></getMetadataResponse>`
	if got := openSealedCovers(t, s.art, string(got)); got != want {
		t.Errorf("response = %s, want %s", got, want)
	}
}

func TestGetMetadataPlaylistItems(t *testing.T) {
	// The longest Subsonic ID that fits into an ID.
	longID := strings.Repeat("x", maxIDLength-len("playlist:"))
	tests := []struct {
		name      string
		playlists []playlist // in the order of the server
		want      []string   // IDs
	}{
		{"order of the server", []playlist{{ID: "pl-2", Name: "Road Trip"}, {ID: "pl-1", Name: "Late Night"}}, []string{"playlist:pl-2", "playlist:pl-1"}},
		{"longest ID", []playlist{{ID: longID, Name: "Road Trip"}}, []string{"playlist:" + longID}},
		{"ID over the limit", []playlist{{ID: longID + "x", Name: "Road Trip"}, {ID: "pl-1", Name: "Late Night"}}, []string{"playlist:pl-1"}},
		{"no playlists", nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			body, err := json.Marshal(tt.playlists)
			if err != nil {
				t.Fatal(err)
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","playlists":{"playlist":`+string(body)+`}}}`)
			}))
			defer srv.Close()
			s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

			// Act
			resp, err := s.getMetadata(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "playlists", 0, 100)

			// Assert
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, item := range resp.Result.Collections {
				got = append(got, item.ID)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("IDs = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestGetMetadataPlaylistTracks(t *testing.T) {
	// Arrange: a playlist with an ID in the form that Gonic builds, and the list of playlists that Sonos gets
	const playlistID = "pl-MS9Sb2FkIFRyaXAtMTcwMDAwMDAwMDAwMC5tM3U="
	var gotID string
	mux := http.NewServeMux()
	mux.HandleFunc("/rest/getPlaylists", func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","playlists":{"playlist":[`+
			`{"id":"`+playlistID+`","name":"Road Trip"}]}}}`)
	})
	mux.HandleFunc("/rest/getPlaylist", func(w http.ResponseWriter, r *http.Request) {
		gotID = r.URL.Query().Get("id")
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","playlist":{"id":"`+playlistID+`","name":"Road Trip","entry":[`+
			`{"id":"tr-7","title":"Other Song"},`+
			`{"id":"tr-2","title":"Second Song","album":"First Album","artist":"CARNÚN","track":2,"duration":215,"contentType":"audio/flac"}]}}}`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}
	creds := credentials{user: "bob", hash: "abc", salt: "def"}
	playlists, err := s.getMetadata(t.Context(), creds, "playlists", 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(playlists.Result.Collections) != 1 {
		t.Fatalf("%d playlists, want 1", len(playlists.Result.Collections))
	}

	// Act: open the playlist with the ID from the list, for its second track only
	resp, err := s.getMetadata(t.Context(), creds, playlists.Result.Collections[0].ID, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	got, err := xml.Marshal(resp)

	// Assert: Subsonic is asked for the playlist in the ID
	if err != nil {
		t.Fatal(err)
	}
	if gotID != playlistID {
		t.Errorf("playlist ID = %q, want %q", gotID, playlistID)
	}
	want := `<getMetadataResponse xmlns="http://www.sonos.com/Services/1.1"><getMetadataResult>` +
		`<index>1</index><count>1</count><total>2</total>` +
		`<mediaMetadata><id>track:tr-2</id><itemType>track</itemType><title>Second Song</title><mimeType>audio/flac</mimeType>` +
		`<trackMetadata><artist>CARNÚN</artist><album>First Album</album><duration>215</duration><trackNumber>2</trackNumber></trackMetadata>` +
		`<dynamic><property><name>rating</name><value>100</value></property></dynamic>` +
		`</mediaMetadata></getMetadataResult></getMetadataResponse>`
	if string(got) != want {
		t.Errorf("response = %s, want %s", got, want)
	}
}

func TestGetMetadataMusicFolders(t *testing.T) {
	// Arrange
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","musicFolders":{"musicFolder":[`+
			`{"id":0,"name":"Music"},`+
			`{"id":1,"name":"Audiobooks"}]}}}`)
	}))
	defer srv.Close()
	s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

	// Act
	resp, err := s.getMetadata(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "folders", 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	got, err := xml.Marshal(resp)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	want := `<getMetadataResponse xmlns="http://www.sonos.com/Services/1.1"><getMetadataResult>` +
		`<index>0</index><count>2</count><total>2</total>` +
		`<mediaCollection><id>musicFolder:0</id><itemType>container</itemType><title>Music</title></mediaCollection>` +
		`<mediaCollection><id>musicFolder:1</id><itemType>container</itemType><title>Audiobooks</title></mediaCollection>` +
		`</getMetadataResult></getMetadataResponse>`
	if string(got) != want {
		t.Errorf("response = %s, want %s", got, want)
	}
}

func TestGetMetadataSingleMusicFolder(t *testing.T) {
	// Arrange: a server with one music folder
	var gotID string
	mux := http.NewServeMux()
	mux.HandleFunc("/rest/getMusicFolders", func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","musicFolders":{"musicFolder":[{"id":1,"name":"Music"}]}}}`)
	})
	mux.HandleFunc("/rest/getIndexes", func(w http.ResponseWriter, r *http.Request) {
		gotID = r.URL.Query().Get("musicFolderId")
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","indexes":{"index":[`+
			`{"name":"C","artist":[{"id":"al-3","name":"CARNÚN"}]}]}}}`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

	// Act
	resp, err := s.getMetadata(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "folders", 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	got, err := xml.Marshal(resp)

	// Assert: the list is the directories of the music folder, not the music folder
	if err != nil {
		t.Fatal(err)
	}
	if gotID != "1" {
		t.Errorf("music folder ID = %q, want %q", gotID, "1")
	}
	want := `<getMetadataResponse xmlns="http://www.sonos.com/Services/1.1"><getMetadataResult>` +
		`<index>0</index><count>1</count><total>1</total>` +
		`<mediaCollection><id>directory:al-3</id><itemType>container</itemType><title>CARNÚN</title></mediaCollection>` +
		`</getMetadataResult></getMetadataResponse>`
	if string(got) != want {
		t.Errorf("response = %s, want %s", got, want)
	}
}

func TestGetMetadataNoMusicFolders(t *testing.T) {
	// Arrange
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","musicFolders":{}}}`)
	}))
	defer srv.Close()
	s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

	// Act
	resp, err := s.getMetadata(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "folders", 0, 100)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if resp.Result.Total != 0 {
		t.Errorf("total = %d, want 0", resp.Result.Total)
	}
}

func TestGetMetadataMusicFolderDirectories(t *testing.T) {
	// Arrange: two music folders, and the list of music folders that Sonos gets
	var gotID string
	mux := http.NewServeMux()
	mux.HandleFunc("/rest/getMusicFolders", func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","musicFolders":{"musicFolder":[`+
			`{"id":0,"name":"Music"},`+
			`{"id":1,"name":"Audiobooks"}]}}}`)
	})
	mux.HandleFunc("/rest/getIndexes", func(w http.ResponseWriter, r *http.Request) {
		gotID = r.URL.Query().Get("musicFolderId")
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","indexes":{"index":[`+
			`{"name":"C","artist":[{"id":"al-3","name":"CARNÚN"}]},`+
			`{"name":"N","artist":[{"id":"al-9","name":"New Artist"}]}]}}}`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}
	creds := credentials{user: "bob", hash: "abc", salt: "def"}
	folders, err := s.getMetadata(t.Context(), creds, "folders", 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(folders.Result.Collections) != 2 {
		t.Fatalf("%d music folders, want 2", len(folders.Result.Collections))
	}

	// Act: open the second music folder with the ID from the list
	resp, err := s.getMetadata(t.Context(), creds, folders.Result.Collections[1].ID, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	got, err := xml.Marshal(resp)

	// Assert: Subsonic is asked for the music folder in the ID
	if err != nil {
		t.Fatal(err)
	}
	if gotID != "1" {
		t.Errorf("music folder ID = %q, want %q", gotID, "1")
	}
	want := `<getMetadataResponse xmlns="http://www.sonos.com/Services/1.1"><getMetadataResult>` +
		`<index>0</index><count>2</count><total>2</total>` +
		`<mediaCollection><id>directory:al-3</id><itemType>container</itemType><title>CARNÚN</title></mediaCollection>` +
		`<mediaCollection><id>directory:al-9</id><itemType>container</itemType><title>New Artist</title></mediaCollection>` +
		`</getMetadataResult></getMetadataResponse>`
	if string(got) != want {
		t.Errorf("response = %s, want %s", got, want)
	}
}

func TestGetMetadataMusicFolderDirectoryKinds(t *testing.T) {
	// Arrange: a directory with directories, one without directories, and one without a count
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","indexes":{"index":[`+
			`{"name":"C","artist":[{"id":"al-3","name":"CARNÚN","albumCount":2},{"id":"al-9","name":"Chi.Otic","albumCount":0}]},`+
			`{"name":"I","artist":[{"id":"al-4","name":"IOK-1"}]}]}}}`)
	}))
	defer srv.Close()
	s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

	// Act
	resp, err := s.getMetadata(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "musicFolder:1", 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	got, err := xml.Marshal(resp)

	// Assert: only the directory without directories is an album that can be played
	if err != nil {
		t.Fatal(err)
	}
	want := `<getMetadataResponse xmlns="http://www.sonos.com/Services/1.1"><getMetadataResult>` +
		`<index>0</index><count>3</count><total>3</total>` +
		`<mediaCollection><id>directory:al-3</id><itemType>container</itemType><title>CARNÚN</title></mediaCollection>` +
		`<mediaCollection><id>directory:al-9</id><itemType>album</itemType><title>Chi.Otic</title><canPlay>true</canPlay></mediaCollection>` +
		`<mediaCollection><id>directory:al-4</id><itemType>container</itemType><title>IOK-1</title></mediaCollection>` +
		`</getMetadataResult></getMetadataResponse>`
	if string(got) != want {
		t.Errorf("response = %s, want %s", got, want)
	}
}

func TestGetMetadataDirectoryKinds(t *testing.T) {
	// A directory with three directories: one has songs, one has only a directory, and one is empty.
	children := map[string]string{
		"al-3": `{"id":"al-4","title":"First Album","isDir":true},{"id":"al-5","title":"Second Album","isDir":true},{"id":"al-6","title":"Empty","isDir":true}`,
		"al-4": `{"id":"tr-8","title":"First Song","isDir":false,"artist":"CARNÚN","artistId":"ar-1"},{"id":"tr-9","title":"Second Song","isDir":false,"artist":"IOK-1","artistId":"ar-2"}`,
		"al-5": `{"id":"al-7","title":"Disc 1","isDir":true}`,
		"al-6": ``,
	}
	const (
		withSongs     = `<mediaCollection><id>directory:al-4</id><itemType>album</itemType><title>First Album</title><artist>CARNÚN</artist><artistId>artist:ar-1</artistId><canPlay>true</canPlay></mediaCollection>`
		withDirectory = `<mediaCollection><id>directory:al-5</id><itemType>container</itemType><title>Second Album</title></mediaCollection>`
		empty         = `<mediaCollection><id>directory:al-6</id><itemType>container</itemType><title>Empty</title></mediaCollection>`
	)
	tests := []struct {
		name      string
		index     int
		count     int
		want      string   // the numbers and the items in the result
		wantAsked []string // the directories that Subsonic is asked for
	}{
		{
			"whole list", 0, 100,
			`<index>0</index><count>3</count><total>3</total>` + withSongs + withDirectory + empty,
			[]string{"al-3", "al-4", "al-5", "al-6"},
		},
		{
			// Only a directory in the page costs a call.
			"second item only", 1, 1,
			`<index>1</index><count>1</count><total>3</total>` + withDirectory,
			[]string{"al-3", "al-5"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var asked []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				id := r.URL.Query().Get("id")
				asked = append(asked, id)
				io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","directory":{"id":"`+id+`","child":[`+children[id]+`]}}}`)
			}))
			defer srv.Close()
			s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

			// Act
			resp, err := s.getMetadata(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "directory:al-3", tt.index, tt.count)
			if err != nil {
				t.Fatal(err)
			}
			got, err := xml.Marshal(resp)

			// Assert: only the directory with songs is an album, with the artist of its first song
			if err != nil {
				t.Fatal(err)
			}
			want := `<getMetadataResponse xmlns="http://www.sonos.com/Services/1.1"><getMetadataResult>` + tt.want + `</getMetadataResult></getMetadataResponse>`
			if string(got) != want {
				t.Errorf("response = %s, want %s", got, want)
			}
			if !slices.Equal(asked, tt.wantAsked) {
				t.Errorf("directories read = %v, want %v", asked, tt.wantAsked)
			}
		})
	}
}

func TestGetMetadataDirectoryKindError(t *testing.T) {
	// Arrange: the second of three directories is gone when gonos reads it
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		asked = append(asked, id)
		switch id {
		case "al-3":
			io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","directory":{"id":"al-3","child":[`+
				`{"id":"al-4","title":"First Album","isDir":true},{"id":"al-5","title":"Second Album","isDir":true},{"id":"al-6","title":"Third Album","isDir":true}]}}}`)
		case "al-4":
			io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","directory":{"id":"al-4","child":[`+
				`{"id":"tr-8","title":"First Song","isDir":false,"artist":"CARNÚN","artistId":"ar-1"}]}}}`)
		default:
			io.WriteString(w, `{"subsonic-response":{"status":"failed","version":"1.16.1","error":{"code":70,"message":"Directory not found"}}}`)
		}
	}))
	defer srv.Close()
	s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

	// Act
	resp, err := s.getMetadata(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "directory:al-3", 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	got, err := xml.Marshal(resp)

	// Assert: the page goes out, and the directories from the failed call on are containers
	if err != nil {
		t.Fatal(err)
	}
	want := `<getMetadataResponse xmlns="http://www.sonos.com/Services/1.1"><getMetadataResult><index>0</index><count>3</count><total>3</total>` +
		`<mediaCollection><id>directory:al-4</id><itemType>album</itemType><title>First Album</title><artist>CARNÚN</artist><artistId>artist:ar-1</artistId><canPlay>true</canPlay></mediaCollection>` +
		`<mediaCollection><id>directory:al-5</id><itemType>container</itemType><title>Second Album</title></mediaCollection>` +
		`<mediaCollection><id>directory:al-6</id><itemType>container</itemType><title>Third Album</title></mediaCollection>` +
		`</getMetadataResult></getMetadataResponse>`
	if string(got) != want {
		t.Errorf("response = %s, want %s", got, want)
	}
	// After the error, gonos reads no more directories.
	if want := []string{"al-3", "al-4", "al-5"}; !slices.Equal(asked, want) {
		t.Errorf("directories read = %v, want %v", asked, want)
	}
}

func TestGetMetadataDirectory(t *testing.T) {
	// Arrange: a directory with a directory and a song
	var gotID string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		if id == "al-4" {
			// gonos also reads the directory in the list, which has no songs.
			io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","directory":{"id":"al-4","name":"First Album"}}}`)
			return
		}
		gotID = id
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","directory":{"id":"al-3","name":"CARNÚN","child":[`+
			`{"id":"al-4","title":"First Album","isDir":true},`+
			`{"id":"tr-9","title":"Loose Song","isDir":false,"album":"CARNÚN","albumId":"al-3","artist":"CARNÚN","artistId":"ar-1",`+
			`"track":1,"duration":215,"contentType":"audio/flac"}]}}}`)
	}))
	defer srv.Close()
	s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

	// Act
	resp, err := s.getMetadata(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "directory:al-3", 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	got, err := xml.Marshal(resp)

	// Assert: Subsonic is asked for the directory in the ID
	if err != nil {
		t.Fatal(err)
	}
	if gotID != "al-3" {
		t.Errorf("directory ID = %q, want %q", gotID, "al-3")
	}
	// The track goes out before the directory, although Subsonic lists the directory first.
	want := `<getMetadataResponse xmlns="http://www.sonos.com/Services/1.1"><getMetadataResult>` +
		`<index>0</index><count>2</count><total>2</total>` +
		`<mediaMetadata><id>track:tr-9</id><itemType>track</itemType><title>Loose Song</title><mimeType>audio/flac</mimeType>` +
		`<trackMetadata><artistId>artist:ar-1</artistId><artist>CARNÚN</artist><albumId>album:al-3</albumId><album>CARNÚN</album>` +
		`<duration>215</duration><trackNumber>1</trackNumber></trackMetadata>` +
		`<dynamic><property><name>rating</name><value>100</value></property></dynamic>` +
		`</mediaMetadata>` +
		`<mediaCollection><id>directory:al-4</id><itemType>container</itemType><title>First Album</title></mediaCollection>` +
		`</getMetadataResult></getMetadataResponse>`
	if string(got) != want {
		t.Errorf("response = %s, want %s", got, want)
	}
}

func TestGetMetadataDirectoryTrackPositions(t *testing.T) {
	// Arrange: a directory with a directory and two songs
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","directory":{"id":"al-3","name":"CARNÚN","child":[`+
			`{"id":"al-4","title":"First Album","isDir":true},`+
			`{"id":"tr-8","title":"First Song","isDir":false},{"id":"tr-9","title":"Second Song","isDir":false}]}}}`)
	}))
	defer srv.Close()
	s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}
	creds := credentials{user: "bob", hash: "abc", salt: "def"}

	for index, want := range []string{"track:tr-8", "track:tr-9"} {
		// Act: the list that the user sees, and the flat list that Sonos plays
		seen, err := s.getMetadata(t.Context(), creds, "directory:al-3", index, 1)
		if err != nil {
			t.Fatal(err)
		}
		played, err := s.getMetadataRecursive(t.Context(), creds, "directory:al-3", index, 1)
		if err != nil {
			t.Fatal(err)
		}

		// Assert: the track has the same position in both lists
		for name, resp := range map[string]getMetadataResponse{"getMetadata": seen, "getMetadataRecursive": played} {
			if items := resp.Result.Metadata; len(items) != 1 || items[0].ID != want {
				t.Errorf("%s at index %d = %+v, want the track %s", name, index, items, want)
			}
		}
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
	resp, err := s.getMetadataRecursive(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "directory:al-3", 1, 1)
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
	creds := credentials{user: "bob", hash: "abc", salt: "def"}
	want, err := s.getMetadata(t.Context(), creds, "album:al-1", 0, 100)
	if err != nil {
		t.Fatal(err)
	}

	// Act
	got, err := s.getMetadataRecursive(t.Context(), creds, "album:al-1", 0, 100)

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
	_, err := (&server{}).getMetadataRecursive(t.Context(), credentials{}, "directory:", 0, 100)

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
	_, err := s.getMetadataRecursive(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "directory:al-3", 0, 100)

	// Assert
	if !errors.Is(err, smapi.ErrLoginUnauthorized) {
		t.Errorf("err = %v, want %v", err, smapi.ErrLoginUnauthorized)
	}
}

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
			_, err := s.getMetadata(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, id, 0, 100)

			// Assert
			if !errors.Is(err, smapi.ErrLoginUnauthorized) {
				t.Errorf("err = %v, want %v", err, smapi.ErrLoginUnauthorized)
			}
		})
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
	resp, err := s.getMediaMetadata(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "track:tr-2")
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
			_, err := (&server{}).getMediaMetadata(t.Context(), credentials{}, tt.id)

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
	_, err := s.getMediaMetadata(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "track:tr-9")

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
			resp, err := s.getExtendedMetadata(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, tt.id)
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
			_, err := s.getExtendedMetadata(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, id)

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
			_, err := (&server{}).getExtendedMetadata(t.Context(), credentials{}, tt.id)

			// Assert
			if !errors.Is(err, smapi.ErrItemNotFound) {
				t.Errorf("err = %v, want %v", err, smapi.ErrItemNotFound)
			}
		})
	}
}

func TestTrackItemMimeType(t *testing.T) {
	tests := []struct {
		name string
		song song
		want string
	}{
		{"type of the file", song{ContentType: "audio/mpeg"}, "audio/mpeg"},
		{"type of the converted stream", song{ContentType: "audio/flac", TranscodedContentType: "audio/mpeg"}, "audio/mpeg"},
		{"other name for FLAC", song{ContentType: "audio/x-flac"}, "audio/flac"},
		{"other name for Ogg", song{ContentType: "audio/ogg"}, "application/ogg"},
		{"converted stream with another name", song{ContentType: "audio/flac", TranscodedContentType: "audio/ogg"}, "application/ogg"},
		{"type that Sonos does not list", song{ContentType: "audio/x-wav"}, "audio/x-wav"},
		{"no type", song{}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := new(server).trackItem(credentials{}, tt.song).MimeType

			// Assert
			if got != tt.want {
				t.Errorf("mimeType = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRootMenu(t *testing.T) {
	seen := map[string]bool{}
	for _, entry := range rootMenu {
		if entry.ID == "" || entry.ItemType == "" || entry.Title == "" {
			t.Errorf("entry %+v has an empty field", entry)
		}
		if seen[entry.ID] {
			t.Errorf("ID %q is used twice", entry.ID)
		}
		seen[entry.ID] = true
	}
}

func TestRootMenuEntries(t *testing.T) {
	// Arrange: a server with no music
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1"}}`)
	}))
	defer srv.Close()
	s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

	for _, entry := range rootMenu {
		t.Run(entry.ID, func(t *testing.T) {
			// Act
			_, err := s.getMetadata(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, entry.ID, 0, 100)

			// Assert: getMetadata answers the ID of the entry
			if err != nil {
				t.Errorf("err = %v, want nil", err)
			}
		})
	}
}

func TestRootMenuAlbumLists(t *testing.T) {
	for _, entry := range rootMenu {
		listType, ok := strings.CutPrefix(entry.ID, "albums:")
		if !ok {
			continue
		}
		t.Run(entry.ID, func(t *testing.T) {
			// Arrange
			fake := &fakeAlbumList{albums: 3}
			srv := httptest.NewServer(fake)
			defer srv.Close()
			s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

			// Act
			resp, err := s.getMetadata(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, entry.ID, 0, 100)

			// Assert: the entry opens the list of its type
			if err != nil {
				t.Fatal(err)
			}
			if got := resp.Result; got.Count != 3 || got.Total != 3 {
				t.Errorf("count, total = %d, %d, want 3, 3", got.Count, got.Total)
			}
			if got := fake.calls[0].Get("type"); got != listType {
				t.Errorf("type = %q, want %q", got, listType)
			}
		})
	}
}

func TestPage(t *testing.T) {
	items := []mediaCollection{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}, {ID: "e"}}
	tests := []struct {
		name      string
		index     int
		count     int
		wantIndex int
		wantIDs   []string
	}{
		{"first page", 0, 2, 0, []string{"a", "b"}},
		{"second page", 2, 2, 2, []string{"c", "d"}},
		{"last page, not full", 4, 2, 4, []string{"e"}},
		{"whole list", 0, 5, 0, []string{"a", "b", "c", "d", "e"}},
		{"count larger than the list", 0, 100, 0, []string{"a", "b", "c", "d", "e"}},
		{"largest count", 1, math.MaxInt, 1, []string{"b", "c", "d", "e"}},
		{"index at the end", 5, 2, 5, nil},
		// The response repeats the index of the request, as the Sonos docs ask.
		{"index past the end", 9, 2, 9, nil},
		{"largest index and count", math.MaxInt, math.MaxInt, math.MaxInt, nil},
		{"negative index", -1, 2, 0, []string{"a", "b"}},
		{"count zero", 0, 0, 0, nil},
		{"negative count", 0, -1, 0, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := page(mediaList{Collections: items}, tt.index, tt.count)

			// Assert
			var ids []string
			for _, item := range got.Collections {
				ids = append(ids, item.ID)
			}
			if !slices.Equal(ids, tt.wantIDs) {
				t.Errorf("items = %q, want %q", ids, tt.wantIDs)
			}
			if got.Index != tt.wantIndex {
				t.Errorf("index = %d, want %d", got.Index, tt.wantIndex)
			}
			if got.Count != len(tt.wantIDs) {
				t.Errorf("count = %d, want %d", got.Count, len(tt.wantIDs))
			}
			if got.Total != len(items) {
				t.Errorf("total = %d, want %d", got.Total, len(items))
			}
		})
	}
}

func TestPageTracksBeforeContainers(t *testing.T) {
	l := mediaList{
		Metadata:    []mediaMetadata{{ID: "x"}, {ID: "y"}, {ID: "z"}},
		Collections: []mediaCollection{{ID: "a"}, {ID: "b"}, {ID: "c"}},
	}
	tests := []struct {
		name    string
		index   int
		count   int
		wantIDs []string
	}{
		{"tracks only", 0, 2, []string{"x", "y"}},
		{"last track and first containers", 2, 3, []string{"z", "a", "b"}},
		{"containers only", 4, 5, []string{"b", "c"}},
		{"whole list", 0, 100, []string{"x", "y", "z", "a", "b", "c"}},
		{"index at the end", 6, 2, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := page(l, tt.index, tt.count)

			// Assert
			var ids []string
			for _, item := range got.Metadata {
				ids = append(ids, item.ID)
			}
			for _, item := range got.Collections {
				ids = append(ids, item.ID)
			}
			if !slices.Equal(ids, tt.wantIDs) {
				t.Errorf("items = %q, want %q", ids, tt.wantIDs)
			}
			if got.Index != tt.index || got.Count != len(tt.wantIDs) || got.Total != 6 {
				t.Errorf("index, count, total = %d, %d, %d, want %d, %d, 6", got.Index, got.Count, got.Total, tt.index, len(tt.wantIDs))
			}
		})
	}
}

func TestPageMaxSize(t *testing.T) {
	// Arrange: a list longer than the largest page
	items := make([]mediaCollection, maxPageSize+1)

	// Act
	got := page(mediaList{Collections: items}, 0, len(items))

	// Assert
	if got.Count != maxPageSize || len(got.Collections) != maxPageSize {
		t.Errorf("count = %d with %d items, want %d", got.Count, len(got.Collections), maxPageSize)
	}
	if got.Total != len(items) {
		t.Errorf("total = %d, want %d", got.Total, len(items))
	}
}

func TestPageEmptyList(t *testing.T) {
	// Act
	got := page(mediaList{}, 0, 100)

	// Assert
	if got.Count != 0 || got.Total != 0 || len(got.Collections) != 0 || len(got.Metadata) != 0 {
		t.Errorf("page = %+v, want no items", got)
	}
}
