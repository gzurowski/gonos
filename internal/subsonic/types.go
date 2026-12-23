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

// Artist is an artist in the music library.
//
// See: https://opensubsonic.github.io/docs/responses/artistid3/
type Artist struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// CoverArt is the ID of the cover image (optional).
	// Gonic sends the artist ID for an image from Last.fm, and otherwise the ID of an album of the artist.
	CoverArt string `json:"coverArt"`
}

// Album is an album in the music library.
//
// See: https://opensubsonic.github.io/docs/responses/albumid3/
type Album struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Artist and ArtistID are empty when the server knows no artist of the album.
	Artist   string `json:"artist"`
	ArtistID string `json:"artistId"`
	// CoverArt is the ID of the cover image.
	CoverArt string `json:"coverArt"`
}

// Song is a song in the music library.
//
// See: https://opensubsonic.github.io/docs/responses/child/
type Song struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Artist string `json:"artist"`
	Album  string `json:"album"`
	// ArtistID and AlbumID are empty when the server sends no ID.
	ArtistID string `json:"artistId"`
	AlbumID  string `json:"albumId"`
	Track    int    `json:"track"`
	// Duration is the length of the song in seconds.
	Duration    int    `json:"duration"`
	ContentType string `json:"contentType"`
	// TranscodedContentType is the type of the stream when Subsonic converts the song.
	// It is empty when Subsonic sends the file as it is.
	TranscodedContentType string `json:"transcodedContentType"`
	// Starred is the date when the user gave the song a star.
	// It is empty for a song without a star.
	Starred string `json:"starred"`
	// CoverArt is the ID of the cover image, which can differ from the cover of the album.
	// It is empty for a song without a cover.
	CoverArt string `json:"coverArt"`
}

// Genre is a genre in the music library. It has no ID: its name identifies it.
//
// See: https://opensubsonic.github.io/docs/responses/genre/
type Genre struct {
	Name       string `json:"value"`
	AlbumCount int    `json:"albumCount"`
}

// Playlist is a playlist in the music library.
//
// See: https://opensubsonic.github.io/docs/responses/playlist/
type Playlist struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// CoverArt is the ID of the cover image (optional).
	// Note:  Gonic sends none.
	CoverArt string `json:"coverArt"`
}

// MusicFolder is one of the folders that the server reads its music from.
//
// See: https://opensubsonic.github.io/docs/responses/musicfolder/
type MusicFolder struct {
	ID   int    `json:"id"` // a number, where every other ID is a string
	Name string `json:"name"`
}

// Directory is a folder below a music folder.
//
// See: https://opensubsonic.github.io/docs/responses/artist/
type Directory struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// AlbumCount is the number of directories in the directory (optional).
	// Gonic sends it in the answer of getIndexes. OpenSubsonic does not define the field.
	AlbumCount *int `json:"albumCount"`
	// CoverArt is the ID of the cover image (optional).
	// Gonic sends it in the answer of getIndexes and for each directory in the answer of getMusicDirectory.
	CoverArt string `json:"coverArt"`
}

// MusicDirectory is one directory with its content: its directories and its songs,
// each list in the order of the server.
type MusicDirectory struct {
	Directory
	Directories []Directory
	Songs       []Song
}
