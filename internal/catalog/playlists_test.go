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
)

func TestGetMetadataPlaylists(t *testing.T) {
	// Arrange
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","playlists":{"playlist":[`+
			`{"id":"`+strings.Repeat("x", maxIDLength)+`","name":"Invalid ID"},`+
			`{"id":"pl-1","name":"Road Trip","songCount":12,"coverArt":"pl-1"},`+
			`{"id":"pl-2","name":"Late Night","songCount":7,"coverArt":"pl-2"}]}}}`)
	}))
	defer srv.Close()
	c := newTestCatalog(t, srv.URL)
	var covers []string
	c.artURI = func(creds subsonic.Credentials, id string) string {
		covers = append(covers, id)
		return testArtURI(creds, id)
	}

	// Act: the second playlist with a valid ID
	resp, err := c.GetMetadata(t.Context(), "playlists", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	got, err := xml.Marshal(resp)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(covers, []string{"pl-2"}) {
		t.Errorf("covers = %q, want only pl-2", covers)
	}
	want := `<getMetadataResponse xmlns="http://www.sonos.com/Services/1.1"><getMetadataResult>` +
		`<index>1</index><count>1</count><total>2</total>` +
		`<mediaCollection><id>playlist:pl-2</id><itemType>playlist</itemType><title>Late Night</title><canPlay>true</canPlay>` +
		`<albumArtURI>https://art.example.com/bob/pl-2</albumArtURI></mediaCollection>` +
		`</getMetadataResult></getMetadataResponse>`
	if string(got) != want {
		t.Errorf("response = %s, want %s", got, want)
	}
}

func TestGetMetadataPlaylistItems(t *testing.T) {
	// The longest Subsonic ID that fits into an ID.
	longID := strings.Repeat("x", maxIDLength-len("playlist:"))
	tests := []struct {
		name      string
		playlists []subsonic.Playlist // in the order of the server
		want      []string            // IDs
	}{
		{"order of the server", []subsonic.Playlist{{ID: "pl-2", Name: "Road Trip"}, {ID: "pl-1", Name: "Late Night"}}, []string{"playlist:pl-2", "playlist:pl-1"}},
		{"longest ID", []subsonic.Playlist{{ID: longID, Name: "Road Trip"}}, []string{"playlist:" + longID}},
		{"ID over the limit", []subsonic.Playlist{{ID: longID + "x", Name: "Road Trip"}, {ID: "pl-1", Name: "Late Night"}}, []string{"playlist:pl-1"}},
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
			c := newTestCatalog(t, srv.URL)

			// Act
			resp, err := c.GetMetadata(t.Context(), "playlists", 0, 100)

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
			`{"id":"tr-7","title":"A Forest"},`+
			`{"id":"tr-2","title":"English Civil War","album":"Give 'Em Enough Rope","artist":"The Clash","track":2,"duration":215,"contentType":"audio/flac"}]}}}`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c := newTestCatalog(t, srv.URL)
	playlists, err := c.GetMetadata(t.Context(), "playlists", 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(playlists.Result.Collections) != 1 {
		t.Fatalf("%d playlists, want 1", len(playlists.Result.Collections))
	}

	// Act: open the playlist with the ID from the list, for its second track only
	resp, err := c.GetMetadata(t.Context(), playlists.Result.Collections[0].ID, 1, 1)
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
		`<mediaMetadata><id>track:tr-2</id><itemType>track</itemType><title>English Civil War</title><mimeType>audio/flac</mimeType>` +
		`<trackMetadata><artist>The Clash</artist><album>Give &#39;Em Enough Rope</album><duration>215</duration><trackNumber>2</trackNumber></trackMetadata>` +
		`<dynamic><property><name>rating</name><value>100</value></property></dynamic>` +
		`</mediaMetadata></getMetadataResult></getMetadataResponse>`
	if string(got) != want {
		t.Errorf("response = %s, want %s", got, want)
	}
}
