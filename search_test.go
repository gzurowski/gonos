package main

import (
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/gzurowski/gonos/internal/smapi"
)

func TestSearch(t *testing.T) {
	tests := []struct {
		id         string
		matches    string // the searchResult3 of Subsonic, with three matches
		countParam string // the parameter with the number of matches that gonos asks for
		want       string // the item of the last match
	}{
		{
			id:         "artists",
			matches:    `{"artist":[{"id":"ar-1","name":"CARNÚN"},{"id":"ar-2","name":"Carousel"},{"id":"ar-3","name":"Oscar"}]}`,
			countParam: "artistCount",
			want:       `<mediaCollection><id>artist:ar-3</id><itemType>artist</itemType><title>Oscar</title></mediaCollection>`,
		},
		{
			id: "albums",
			matches: `{"album":[{"id":"al-1","name":"Carnival"},{"id":"al-2","name":"Car Songs"},` +
				`{"id":"al-3","name":"Cargo","artist":"CARNÚN","artistId":"ar-1"}]}`,
			countParam: "albumCount",
			want: `<mediaCollection><id>album:al-3</id><itemType>album</itemType><title>Cargo</title>` +
				`<artist>CARNÚN</artist><artistId>artist:ar-1</artistId><canPlay>true</canPlay></mediaCollection>`,
		},
		{
			id: "tracks",
			matches: `{"song":[{"id":"tr-1","title":"Car Wash"},{"id":"tr-2","title":"Scars"},` +
				`{"id":"tr-3","title":"Cardinal","album":"Cargo","albumId":"al-3","artist":"CARNÚN","artistId":"ar-1",` +
				`"track":2,"duration":215,"contentType":"audio/flac"}]}`,
			countParam: "songCount",
			want: `<mediaMetadata><id>track:tr-3</id><itemType>track</itemType><title>Cardinal</title><mimeType>audio/flac</mimeType>` +
				`<trackMetadata><artistId>artist:ar-1</artistId><artist>CARNÚN</artist><albumId>album:al-3</albumId><album>Cargo</album>` +
				`<duration>215</duration><trackNumber>2</trackNumber></trackMetadata>` +
				`<dynamic><property><name>rating</name><value>100</value></property></dynamic></mediaMetadata>`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			// Arrange
			var call url.Values
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				call = r.URL.Query()
				io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","searchResult3":`+tt.matches+`}}`)
			}))
			defer srv.Close()
			s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

			// Act: the last match only
			resp, err := s.search(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, tt.id, "car", 2, 1)
			if err != nil {
				t.Fatal(err)
			}
			got, err := xml.Marshal(resp)

			// Assert: Subsonic is asked for the first matches of one kind, as the user in the token
			if err != nil {
				t.Fatal(err)
			}
			if query := call.Get("query"); query != "car" {
				t.Errorf("query = %q, want %q", query, "car")
			}
			if count, want := call.Get(tt.countParam), strconv.Itoa(maxSearchResults); count != want {
				t.Errorf("%s = %q, want %q", tt.countParam, count, want)
			}
			if user := call.Get("u"); user != "bob" {
				t.Errorf("user = %q, want %q", user, "bob")
			}
			want := `<searchResponse xmlns="http://www.sonos.com/Services/1.1"><searchResult>` +
				`<index>2</index><count>1</count><total>3</total>` + tt.want + `</searchResult></searchResponse>`
			if string(got) != want {
				t.Errorf("response = %s, want %s", got, want)
			}
		})
	}
}

func TestSearchTerm(t *testing.T) {
	// The longest term that gonos sends to Subsonic.
	longTerm := strings.Repeat("x", maxTermLength)
	tests := []struct {
		name string
		term string
		want []string // the queries that Subsonic gets
	}{
		{"spaces around the term", "  first album\n", []string{"first album"}},
		{"longest term", longTerm, []string{longTerm}},
		{"longest term with spaces around it", " " + longTerm + " ", []string{longTerm}},
		{"no term", "", nil},
		{"only spaces", " \t\n", nil},
		{"term over the limit", longTerm + "x", nil},
		// 65 characters, but 130 bytes.
		{"limit counts bytes", strings.Repeat("é", 65), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange: a server that finds one artist for every query
			var queries []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				queries = append(queries, r.URL.Query().Get("query"))
				io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","searchResult3":{"artist":[{"id":"ar-1","name":"CARNÚN"}]}}}`)
			}))
			defer srv.Close()
			s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

			// Act
			resp, err := s.search(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "artists", tt.term, 0, 100)

			// Assert: a term that Subsonic does not get has no matches
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(queries, tt.want) {
				t.Errorf("queries = %q, want %q", queries, tt.want)
			}
			if got := resp.Result; got.Count != len(tt.want) || got.Total != len(tt.want) || len(got.Collections) != len(tt.want) {
				t.Errorf("count, total = %d, %d with %d items, want %d for each", got.Count, got.Total, len(got.Collections), len(tt.want))
			}
		})
	}
}

func TestSearchRejects(t *testing.T) {
	tests := []struct {
		name string
		id   string
	}{
		{"no category", ""},
		{"unknown category", "nothing"},
		{"category in another case", "Artists"},
		{"ID of an item", "artist:ar-1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			_, err := (&server{}).search(t.Context(), credentials{}, tt.id, "car", 0, 100)

			// Assert
			if !errors.Is(err, smapi.ErrItemNotFound) {
				t.Errorf("err = %v, want %v", err, smapi.ErrItemNotFound)
			}
		})
	}
}

func TestSearchMenu(t *testing.T) {
	// Arrange: the search menu needs no Subsonic server
	s := &server{}

	// Act
	resp, err := s.getMetadata(t.Context(), credentials{}, "search", 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	got, err := xml.Marshal(resp)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	want := `<getMetadataResponse xmlns="http://www.sonos.com/Services/1.1"><getMetadataResult>` +
		`<index>0</index><count>3</count><total>3</total>` +
		`<mediaCollection><id>artists</id><itemType>search</itemType><title>Artists</title></mediaCollection>` +
		`<mediaCollection><id>albums</id><itemType>search</itemType><title>Albums</title></mediaCollection>` +
		`<mediaCollection><id>tracks</id><itemType>search</itemType><title>Tracks</title></mediaCollection>` +
		`</getMetadataResult></getMetadataResponse>`
	if string(got) != want {
		t.Errorf("response = %s, want %s", got, want)
	}
}

func TestSearchMenuCategories(t *testing.T) {
	// Arrange: a server that finds nothing
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","searchResult3":{}}}`)
	}))
	defer srv.Close()
	s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

	for _, entry := range searchMenu {
		t.Run(entry.ID, func(t *testing.T) {
			// Act
			_, err := s.search(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, entry.ID, "car", 0, 100)

			// Assert: search answers the category of the entry
			if err != nil {
				t.Errorf("err = %v, want nil", err)
			}
		})
	}
}

func TestSearchSubsonicError(t *testing.T) {
	// Arrange: the password changed after the login
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"failed","version":"1.16.1","error":{"code":40,"message":"Wrong username or password"}}}`)
	}))
	defer srv.Close()
	s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

	for _, id := range []string{"artists", "albums", "tracks"} {
		t.Run(id, func(t *testing.T) {
			// Act
			_, err := s.search(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, id, "car", 0, 100)

			// Assert
			if !errors.Is(err, smapi.ErrLoginUnauthorized) {
				t.Errorf("err = %v, want %v", err, smapi.ErrLoginUnauthorized)
			}
		})
	}
}
