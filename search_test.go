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
	// Arrange
	var call url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		call = r.URL.Query()
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","searchResult3":{"artist":[`+
			`{"id":"ar-1","name":"CARNÚN"},{"id":"ar-2","name":"Carousel"},{"id":"ar-3","name":"Oscar"}]}}}`)
	}))
	defer srv.Close()
	s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

	// Act: the second match only
	resp, err := s.search(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "artists", "car", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	got, err := xml.Marshal(resp)

	// Assert: Subsonic is asked for the first matches, as the user in the token
	if err != nil {
		t.Fatal(err)
	}
	if query := call.Get("query"); query != "car" {
		t.Errorf("query = %q, want %q", query, "car")
	}
	if count, want := call.Get("artistCount"), strconv.Itoa(maxSearchResults); count != want {
		t.Errorf("artistCount = %q, want %q", count, want)
	}
	if user := call.Get("u"); user != "bob" {
		t.Errorf("user = %q, want %q", user, "bob")
	}
	want := `<searchResponse xmlns="http://www.sonos.com/Services/1.1"><searchResult>` +
		`<index>1</index><count>1</count><total>3</total>` +
		`<mediaCollection><id>artist:ar-2</id><itemType>artist</itemType><title>Carousel</title></mediaCollection>` +
		`</searchResult></searchResponse>`
	if string(got) != want {
		t.Errorf("response = %s, want %s", got, want)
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

func TestSearchSubsonicError(t *testing.T) {
	// Arrange: the password changed after the login
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"failed","version":"1.16.1","error":{"code":40,"message":"Wrong username or password"}}}`)
	}))
	defer srv.Close()
	s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

	// Act
	_, err := s.search(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "artists", "car", 0, 100)

	// Assert
	if !errors.Is(err, smapi.ErrLoginUnauthorized) {
		t.Errorf("err = %v, want %v", err, smapi.ErrLoginUnauthorized)
	}
}
