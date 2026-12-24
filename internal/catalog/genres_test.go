package catalog

import (
	"encoding/json"
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/gzurowski/gonos/internal/subsonic"
	"github.com/gzurowski/gonos/internal/subsonic/subsonictest"
)

func TestGetMetadataGenres(t *testing.T) {
	// Arrange
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","genres":{"genre":[`+
			`{"songCount":25,"albumCount":2,"value":"Hip-Hop/Rap"},`+
			`{"songCount":4,"albumCount":0,"value":"Blues"},`+
			`{"songCount":40,"albumCount":4,"value":"Ambient"},`+
			`{"songCount":9,"albumCount":1,"value":"Rock"}]}}}`)
	}))
	defer srv.Close()
	c := newTestCatalog(t, srv.URL)

	// Act: the second genre only
	resp, err := c.GetMetadata(t.Context(), "genres", 1, 1)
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
		genres []subsonic.Genre // in the order of the server
		want   []string         // IDs
	}{
		{"sorted by name, without regard to case", []subsonic.Genre{{Name: "Rock", AlbumCount: 1}, {Name: "ambient", AlbumCount: 1}, {Name: "Blues", AlbumCount: 1}}, []string{"genre:ambient", "genre:Blues", "genre:Rock"}},
		{"genre without albums", []subsonic.Genre{{Name: "Live", AlbumCount: 0}, {Name: "Rock", AlbumCount: 2}}, []string{"genre:Rock"}},
		{"negative album count", []subsonic.Genre{{Name: "Live", AlbumCount: -1}, {Name: "Rock", AlbumCount: 2}}, []string{"genre:Rock"}},
		{"genre without a name", []subsonic.Genre{{Name: "", AlbumCount: 3}, {Name: "Rock", AlbumCount: 2}}, []string{"genre:Rock"}},
		{"longest ID", []subsonic.Genre{{Name: longName, AlbumCount: 1}}, []string{"genre:" + longName}},
		{"ID over the limit", []subsonic.Genre{{Name: longName + "x", AlbumCount: 1}, {Name: "Rock", AlbumCount: 2}}, []string{"genre:Rock"}},
		// 62 characters, but 124 bytes.
		{"limit counts bytes", []subsonic.Genre{{Name: strings.Repeat("é", 62), AlbumCount: 1}}, nil},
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
			c := newTestCatalog(t, srv.URL)

			// Act
			resp, err := c.GetMetadata(t.Context(), "genres", 0, 100)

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
	fake := &subsonictest.AlbumList{Total: 3}
	mux := http.NewServeMux()
	mux.Handle("/rest/getAlbumList2", fake)
	mux.HandleFunc("/rest/getGenres", func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","genres":{"genre":[`+
			`{"songCount":25,"albumCount":3,"value":"Electronic: Drum & Bass"}]}}}`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c := newTestCatalog(t, srv.URL)
	genres, err := c.GetMetadata(t.Context(), "genres", 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(genres.Result.Collections) != 1 {
		t.Fatalf("%d genres, want 1", len(genres.Result.Collections))
	}

	// Act: open the genre with the ID from the list, for its second album only
	resp, err := c.GetMetadata(t.Context(), genres.Result.Collections[0].ID, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	got, err := xml.Marshal(resp)

	// Assert: the call for the page and the calls for the total name the genre
	if err != nil {
		t.Fatal(err)
	}
	for _, query := range fake.Calls {
		if listType, genre := query.Get("type"), query.Get("genre"); listType != "byGenre" || genre != "Electronic: Drum & Bass" {
			t.Errorf("call for the type %q and the genre %q, want %q and %q", listType, genre, "byGenre", "Electronic: Drum & Bass")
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
