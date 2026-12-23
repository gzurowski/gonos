package main

import (
	"encoding/xml"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"testing"

	"github.com/gzurowski/gonos/internal/smapi"
	"github.com/gzurowski/gonos/internal/subsonic/subsonictest"
)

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
	resp, err := s.getMetadata(t.Context(), testCreds, "artist:16", 1, 1)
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
			fake := &subsonictest.AlbumList{Total: tt.albums}
			srv := httptest.NewServer(fake)
			defer srv.Close()
			s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

			// Act
			resp, err := s.getMetadata(t.Context(), testCreds, "albums:random", tt.index, tt.count)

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
			if len(fake.Calls) != 1 {
				t.Fatalf("%d calls, want 1", len(fake.Calls))
			}
			query := fake.Calls[0]
			if listType, size, offset := query.Get("type"), query.Get("size"), query.Get("offset"); listType != "random" || size != "100" || offset != "0" {
				t.Errorf("call for %s albums from %s of the type %q, want 100 from 0 of the type %q", size, offset, listType, "random")
			}
		})
	}
}

func TestGetMetadataAlbumList(t *testing.T) {
	// Arrange
	fake := &subsonictest.AlbumList{Total: 3}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

	// Act: the second album only
	resp, err := s.getMetadata(t.Context(), testCreds, "albums:newest", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	got, err := xml.Marshal(resp)

	// Assert: every call asks for the list type in the ID
	if err != nil {
		t.Fatal(err)
	}
	for _, query := range fake.Calls {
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
			fake := &subsonictest.AlbumList{Total: tt.albums}
			srv := httptest.NewServer(fake)
			defer srv.Close()
			s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

			// Act
			resp, err := s.getMetadata(t.Context(), testCreds, "albums:starred", tt.index, tt.count)

			// Assert
			if err != nil {
				t.Fatal(err)
			}
			got := resp.Result
			if got.Index != tt.wantIndex || got.Count != tt.wantCount || got.Total != tt.wantTotal {
				t.Errorf("index, count, total = %d, %d, %d, want %d, %d, %d", got.Index, got.Count, got.Total, tt.wantIndex, tt.wantCount, tt.wantTotal)
			}
			want := make([]smapi.MediaCollection, tt.wantCount)
			for i := range want {
				n := strconv.Itoa(tt.wantIndex + i)
				want[i] = smapi.MediaCollection{ID: "album:al-" + n, ItemType: smapi.ItemAlbum, Title: "Album " + n, CanPlay: true}
			}
			if !slices.Equal(got.Collections, want) {
				t.Errorf("got %d albums, want the %d from %d on in the order of the list", len(got.Collections), tt.wantCount, tt.wantIndex)
			}
			if len(fake.Calls) == 0 || len(fake.Calls) > tt.maxCalls {
				t.Fatalf("%d calls, want 1 to %d", len(fake.Calls), tt.maxCalls)
			}
			if first := fake.Calls[0].Get("size") + " from " + fake.Calls[0].Get("offset"); first != tt.wantFirst {
				t.Errorf("first call = %q, want %q", first, tt.wantFirst)
			}
			for _, query := range fake.Calls {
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
				io.WriteString(w, subsonictest.AlbumListJSON(0, 1))
			}))
			defer srv.Close()
			s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

			// Act
			_, err := s.getMetadata(t.Context(), testCreds, "albums:newest", 0, 1)

			// Assert
			if !errors.Is(err, smapi.ErrLoginUnauthorized) {
				t.Errorf("err = %v, want %v", err, smapi.ErrLoginUnauthorized)
			}
		})
	}
}

func TestGetMetadataGenreAlbums(t *testing.T) {
	// Arrange: a genre with a name that a URL must escape, and the list of genres that Sonos gets
	fake := &subsonictest.AlbumList{Total: 3}
	mux := http.NewServeMux()
	mux.Handle("/rest/getAlbumList2", fake)
	mux.HandleFunc("/rest/getGenres", func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","genres":{"genre":[`+
			`{"songCount":25,"albumCount":3,"value":"Drum & Bass"}]}}}`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}
	genres, err := s.getMetadata(t.Context(), testCreds, "genres", 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(genres.Result.Collections) != 1 {
		t.Fatalf("%d genres, want 1", len(genres.Result.Collections))
	}

	// Act: open the genre with the ID from the list, for its second album only
	resp, err := s.getMetadata(t.Context(), testCreds, genres.Result.Collections[0].ID, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	got, err := xml.Marshal(resp)

	// Assert: the call for the page and the calls for the total name the genre
	if err != nil {
		t.Fatal(err)
	}
	for _, query := range fake.Calls {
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
	resp, err := s.getMetadata(t.Context(), testCreds, "album:al-1", 1, 1)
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
