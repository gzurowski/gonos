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
			`{"id":"al-2","name":"Second Album"},{"id":"al-1","name":"First Album"}]}}}`)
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
		`<mediaCollection><id>album:al-1</id><itemType>album</itemType><title>First Album</title></mediaCollection>` +
		`</getMetadataResult></getMetadataResponse>`
	if string(got) != want {
		t.Errorf("response = %s, want %s", got, want)
	}
}

func TestGetMetadataSubsonicError(t *testing.T) {
	// Arrange: the password changed after the login
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"failed","version":"1.16.1","error":{"code":40,"message":"Wrong username or password"}}}`)
	}))
	defer srv.Close()
	s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

	// Act
	_, err := s.getMetadata(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "artists", 0, 100)

	// Assert
	if !errors.Is(err, smapi.ErrLoginUnauthorized) {
		t.Errorf("err = %v, want %v", err, smapi.ErrLoginUnauthorized)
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
			got := page(items, tt.index, tt.count)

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

func TestPageMaxSize(t *testing.T) {
	// Arrange: a list longer than the largest page
	items := make([]mediaCollection, maxPageSize+1)

	// Act
	got := page(items, 0, len(items))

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
	got := page(nil, 0, 100)

	// Assert
	if got.Count != 0 || got.Total != 0 || len(got.Collections) != 0 {
		t.Errorf("page = %+v, want no items", got)
	}
}
