package main

import (
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/gzurowski/gonos/internal/smapi"
)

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
	resp, err := s.getMetadata(t.Context(), testCreds, "folders", 0, 100)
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
	resp, err := s.getMetadata(t.Context(), testCreds, "folders", 0, 100)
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
	resp, err := s.getMetadata(t.Context(), testCreds, "folders", 0, 100)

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
	folders, err := s.getMetadata(t.Context(), testCreds, "folders", 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(folders.Result.Collections) != 2 {
		t.Fatalf("%d music folders, want 2", len(folders.Result.Collections))
	}

	// Act: open the second music folder with the ID from the list
	resp, err := s.getMetadata(t.Context(), testCreds, folders.Result.Collections[1].ID, 0, 100)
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
	resp, err := s.getMetadata(t.Context(), testCreds, "musicFolder:1", 0, 100)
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
			resp, err := s.getMetadata(t.Context(), testCreds, "directory:al-3", tt.index, tt.count)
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
	resp, err := s.getMetadata(t.Context(), testCreds, "directory:al-3", 0, 100)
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
	resp, err := s.getMetadata(t.Context(), testCreds, "directory:al-3", 0, 100)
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

	for index, want := range []string{"track:tr-8", "track:tr-9"} {
		// Act: the list that the user sees, and the flat list that Sonos plays
		seen, err := s.getMetadata(t.Context(), testCreds, "directory:al-3", index, 1)
		if err != nil {
			t.Fatal(err)
		}
		played, err := s.getMetadataRecursive(t.Context(), testCreds, "directory:al-3", index, 1)
		if err != nil {
			t.Fatal(err)
		}

		// Assert: the track has the same position in both lists
		for name, resp := range map[string]smapi.GetMetadataResponse{"getMetadata": seen, "getMetadataRecursive": played} {
			if items := resp.Result.Metadata; len(items) != 1 || items[0].ID != want {
				t.Errorf("%s at index %d = %+v, want the track %s", name, index, items, want)
			}
		}
	}
}
