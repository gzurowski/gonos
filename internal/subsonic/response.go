package subsonic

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
