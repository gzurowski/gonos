package subsonic

import (
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
)

const maxResponseSize = 32 << 20 // 32 MiB

// response is the content of an API response.
// Besides the status, it holds the result of the endpoint that was called.
//
// See: https://opensubsonic.github.io/docs/responses/subsonic-response/
type response struct {
	Status string `json:"status"`
	Error  *Error `json:"error"`

	// Artists is the result of getArtists. The server puts the artists in groups,
	// one for each index such as "C".
	//
	// See: https://opensubsonic.github.io/docs/responses/artistsid3/
	Artists struct {
		Index []struct {
			Artist []Artist `json:"artist"`
		} `json:"index"`
	} `json:"artists"`

	// Artist is the result of getArtist: one artist with their albums.
	//
	// See: https://opensubsonic.github.io/docs/responses/artistwithalbumsid3/
	Artist struct {
		Artist
		Album []Album `json:"album"`
	} `json:"artist"`

	// Album is the result of getAlbum: one album with its songs.
	//
	// See: https://opensubsonic.github.io/docs/responses/albumid3withsongs/
	Album struct {
		Album
		Song []Song `json:"song"`
	} `json:"album"`

	// AlbumList2 is the result of getAlbumList2: one page of a list of albums.
	//
	// See: https://opensubsonic.github.io/docs/responses/albumlist2/
	AlbumList2 struct {
		Album []Album `json:"album"`
	} `json:"albumList2"`

	// Genres is the result of getGenres: all genres of the music library.
	//
	// See: https://opensubsonic.github.io/docs/responses/genres/
	Genres struct {
		Genre []Genre `json:"genre"`
	} `json:"genres"`

	// Song is the result of getSong: one song.
	//
	// See: https://opensubsonic.github.io/docs/responses/child/
	Song Song `json:"song"`

	// Playlists is the result of getPlaylists: the playlists that the user can play.
	//
	// See: https://opensubsonic.github.io/docs/responses/playlists/
	Playlists struct {
		Playlist []Playlist `json:"playlist"`
	} `json:"playlists"`

	// Playlist is the result of getPlaylist: one playlist with its songs.
	//
	// See: https://opensubsonic.github.io/docs/responses/playlistwithsongs/
	Playlist struct {
		Entry []Song `json:"entry"`
	} `json:"playlist"`

	// SearchResult3 is the result of search3.
	SearchResult3 searchResult3 `json:"searchResult3"`

	// MusicFolders is the result of getMusicFolders.
	//
	// See: https://opensubsonic.github.io/docs/responses/musicfolders/
	MusicFolders struct {
		MusicFolder []MusicFolder `json:"musicFolder"`
	} `json:"musicFolders"`

	// Indexes is the result of getIndexes. The server puts the directories in groups,
	// as it does for Artists. The API gives a directory the name "artist" here.
	//
	// See: https://opensubsonic.github.io/docs/responses/indexes/
	Indexes struct {
		Index []struct {
			Artist []Directory `json:"artist"`
		} `json:"index"`
	} `json:"indexes"`

	// Directory is the result of getMusicDirectory: one directory with its content.
	//
	// See: https://opensubsonic.github.io/docs/responses/directory/
	Directory struct {
		Directory
		Child []struct {
			Song
			// IsDir marks a directory, which has its name in the title.
			IsDir bool `json:"isDir"`
		} `json:"child"`
	} `json:"directory"`
}

// decodeResponse reads the JSON document of an API response from r.
// If the document reports an error, decodeResponse return it.
func decodeResponse(r io.Reader) (*response, error) {
	// Reading up to the end lets the connection be reused.
	data, err := io.ReadAll(io.LimitReader(r, maxResponseSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxResponseSize {
		return nil, fmt.Errorf("response exceeds %d bytes", maxResponseSize)
	}
	var body struct {
		Response response `json:"subsonic-response"`
	}
	if err := json.Unmarshal(data, &body); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	if e := body.Response.Error; e != nil {
		return nil, e
	}
	if s := body.Response.Status; s != "ok" {
		return nil, fmt.Errorf("status %q, want \"ok\"", s)
	}
	return &body.Response, nil
}

// Subsonic can return a JSON error with HTTP 200 instead of audio or cover art.
// Only read the body for JSON. The caller owns the stream.
func checkMediaResponse(resp *http.Response, want string) (string, error) {
	mediaType, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if mediaType == "application/json" {
		if _, err := decodeResponse(resp.Body); err != nil {
			return "", err
		}
		return "", fmt.Errorf("JSON document in place of %s", want)
	}
	return mediaType, nil
}
