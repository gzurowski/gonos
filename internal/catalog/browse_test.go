package catalog

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/gzurowski/gonos/internal/smapi"
	"github.com/gzurowski/gonos/internal/subsonic"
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
			`{"name":"C","artist":[{"id":"16","name":"CARNÚN"},{"id":"27","name":"Chi.Otic"}]},`+
			`{"name":"I","artist":[{"id":"13","name":"IOK-1"}]}]}}}`)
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
		`<mediaCollection><id>artist:27</id><itemType>artist</itemType><title>Chi.Otic</title></mediaCollection>` +
		`</getMetadataResult></getMetadataResponse>`
	if string(got) != want {
		t.Errorf("response = %s, want %s", got, want)
	}
}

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
			`{"id":"tr-7","title":"Other Song"},`+
			`{"id":"tr-2","title":"Second Song","album":"First Album","artist":"CARNÚN","track":2,"duration":215,"contentType":"audio/flac"}]}}}`)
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
		`<mediaMetadata><id>track:tr-2</id><itemType>track</itemType><title>Second Song</title><mimeType>audio/flac</mimeType>` +
		`<trackMetadata><artist>CARNÚN</artist><album>First Album</album><duration>215</duration><trackNumber>2</trackNumber></trackMetadata>` +
		`<dynamic><property><name>rating</name><value>100</value></property></dynamic>` +
		`</mediaMetadata></getMetadataResult></getMetadataResponse>`
	if string(got) != want {
		t.Errorf("response = %s, want %s", got, want)
	}
}
