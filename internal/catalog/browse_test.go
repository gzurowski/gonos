package catalog

import (
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/gzurowski/gonos/internal/smapi"
	"github.com/gzurowski/gonos/internal/subsonic/subsonictest"
)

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
	c := newTestCatalog(t, srv.URL)

	for _, entry := range rootMenu {
		t.Run(entry.ID, func(t *testing.T) {
			// Act
			_, err := c.GetMetadata(t.Context(), entry.ID, 0, 100)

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
			fake := &subsonictest.AlbumList{Total: 3}
			srv := httptest.NewServer(fake)
			defer srv.Close()
			c := newTestCatalog(t, srv.URL)

			// Act
			resp, err := c.GetMetadata(t.Context(), entry.ID, 0, 100)

			// Assert: the entry opens the list of its type
			if err != nil {
				t.Fatal(err)
			}
			if got := resp.Result; got.Count != 3 || got.Total != 3 {
				t.Errorf("count, total = %d, %d, want 3, 3", got.Count, got.Total)
			}
			if got := fake.Calls[0].Get("type"); got != listType {
				t.Errorf("type = %q, want %q", got, listType)
			}
		})
	}
}

func TestGetMetadataRoot(t *testing.T) {
	// Arrange: the root menu needs no Subsonic server
	c := new(Catalog)

	// Act: the first two entries of the root menu
	resp, err := c.GetMetadata(t.Context(), "root", 0, 2)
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
		{"root with a suffix", "root:1"},
		{"missing prefix", ":artists"},
		{"artist without a separator", "artist"},
		{"artist without an ID", "artist:"},
		{"album without an ID", "album:"},
		{"album list without a type", "albums:"},
		{"album list type that is not offered", "albums:alphabeticalByArtist"},
		{"album list type that needs more parameters", "albums:byGenre"},
		{"album list type in another case", "albums:Newest"},
		{"album list with a suffix", "albums:newest:extra"},
		{"genre without a name", "genre:"},
		{"year without a number", "year:"},
		{"year that is not a number", "year:199x"},
		{"year below the range", "year:0"},
		{"year above the range", "year:10000"},
		{"playlist without an ID", "playlist:"},
		{"music folder without a number", "musicFolder:"},
		{"music folder with an ID that is not a number", "musicFolder:al-3"},
		{"music folder with a suffix", "musicFolder:1:2"},
		{"number without a prefix", "1"},
		{"directory without an ID", "directory:"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			_, err := new(Catalog).GetMetadata(t.Context(), tt.id, 0, 100)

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
			`{"name":"C","artist":[{"id":"16","name":"The Clash"},{"id":"27","name":"The Cure"}]},`+
			`{"name":"W","artist":[{"id":"13","name":"Wire"}]}]}}}`)
	}))
	defer srv.Close()
	c := newTestCatalog(t, srv.URL)

	// Act: the second artist only
	resp, err := c.GetMetadata(t.Context(), "artists", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	got, err := xml.Marshal(resp)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if gotUser != "bob" {
		t.Errorf("user = %q, want %q", gotUser, "bob")
	}
	want := `<getMetadataResponse xmlns="http://www.sonos.com/Services/1.1"><getMetadataResult>` +
		`<index>1</index><count>1</count><total>3</total>` +
		`<mediaCollection><id>artist:27</id><itemType>artist</itemType><title>The Cure</title></mediaCollection>` +
		`</getMetadataResult></getMetadataResponse>`
	if string(got) != want {
		t.Errorf("response = %s, want %s", got, want)
	}
}
