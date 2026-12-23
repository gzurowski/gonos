package main

import (
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	// subsonicAPIVersion is the version of the Subsonic API used.
	//
	// See: https://opensubsonic.github.io/docs/subsonic-versions/
	subsonicAPIVersion = "1.16.1"
	subsonicClientName = "gonos"

	// subsonicTimeout is the maximum duration of an API call.
	subsonicTimeout = 30 * time.Second

	// subsonicMaxResponseSize is the maximum size of an API response.
	subsonicMaxResponseSize = 32 << 20 // 32 MiB

	// subsonicMaxCoverArtSize is the maximum size of a cover image.
	subsonicMaxCoverArtSize = 8 << 20 // 8 MiB
)

// credentials is a Subsonic login without the password.
// The server accepts the hash and its salt in place of the password.
//
// See: https://opensubsonic.github.io/docs/api-reference/#authentication
type credentials struct {
	user string
	hash string // sent as t: hex MD5 of password + salt
	salt string // sent as s
}

// newCredentials hashes the password with a new salt,
// so that the password itself does not have to be kept.
func newCredentials(user, password string) credentials {
	salt := rand.Text()
	return credentials{
		user: user,
		hash: passwordHash(password, salt),
		salt: salt,
	}
}

// passwordHash uses MD5 because the Subsonic API prescribes it.
func passwordHash(password, salt string) string {
	sum := md5.Sum([]byte(password + salt))
	return hex.EncodeToString(sum[:])
}

// query returns the parameters that every API call carries.
func (c credentials) query() url.Values {
	return url.Values{
		"u": {c.user},
		"t": {c.hash},
		"s": {c.salt},
		"v": {subsonicAPIVersion},
		"c": {subsonicClientName},
		"f": {"json"},
	}
}

// subsonicResponse is the content of an API response.
// Besides the status, it holds the result of the endpoint that was called.
//
// See: https://opensubsonic.github.io/docs/responses/subsonic-response/
type subsonicResponse struct {
	Status string         `json:"status"`
	Error  *subsonicError `json:"error"`

	// Artists is the result of getArtists. The server puts the artists in groups,
	// one for each index such as "C".
	//
	// See: https://opensubsonic.github.io/docs/responses/artistsid3/
	Artists struct {
		Index []struct {
			Artist []artist `json:"artist"`
		} `json:"index"`
	} `json:"artists"`

	// Artist is the result of getArtist: one artist with their albums.
	//
	// See: https://opensubsonic.github.io/docs/responses/artistwithalbumsid3/
	Artist struct {
		artist
		Album []album `json:"album"`
	} `json:"artist"`

	// Album is the result of getAlbum: one album with its songs.
	//
	// See: https://opensubsonic.github.io/docs/responses/albumid3withsongs/
	Album struct {
		album
		Song []song `json:"song"`
	} `json:"album"`

	// AlbumList2 is the result of getAlbumList2: one page of a list of albums.
	//
	// See: https://opensubsonic.github.io/docs/responses/albumlist2/
	AlbumList2 struct {
		Album []album `json:"album"`
	} `json:"albumList2"`

	// Genres is the result of getGenres: all genres of the music library.
	//
	// See: https://opensubsonic.github.io/docs/responses/genres/
	Genres struct {
		Genre []genre `json:"genre"`
	} `json:"genres"`

	// Song is the result of getSong: one song.
	//
	// See: https://opensubsonic.github.io/docs/responses/child/
	Song song `json:"song"`

	// Playlists is the result of getPlaylists: the playlists that the user can play.
	//
	// See: https://opensubsonic.github.io/docs/responses/playlists/
	Playlists struct {
		Playlist []playlist `json:"playlist"`
	} `json:"playlists"`

	// Playlist is the result of getPlaylist: one playlist with its songs.
	//
	// See: https://opensubsonic.github.io/docs/responses/playlistwithsongs/
	Playlist struct {
		Entry []song `json:"entry"`
	} `json:"playlist"`

	// SearchResult3 is the result of search3.
	SearchResult3 searchResult3 `json:"searchResult3"`

	// MusicFolders is the result of getMusicFolders.
	//
	// See: https://opensubsonic.github.io/docs/responses/musicfolders/
	MusicFolders struct {
		MusicFolder []musicFolder `json:"musicFolder"`
	} `json:"musicFolders"`

	// Indexes is the result of getIndexes. The server puts the directories in groups,
	// as it does for Artists. The API gives a directory the name "artist" here.
	//
	// See: https://opensubsonic.github.io/docs/responses/indexes/
	Indexes struct {
		Index []struct {
			Artist []directory `json:"artist"`
		} `json:"index"`
	} `json:"indexes"`

	// Directory is the result of getMusicDirectory: one directory with its content.
	//
	// See: https://opensubsonic.github.io/docs/responses/directory/
	Directory struct {
		directory
		Child []struct {
			song
			// IsDir marks a directory, which has its name in the title.
			IsDir bool `json:"isDir"`
		} `json:"child"`
	} `json:"directory"`
}

// artist is an artist in the music library.
//
// See: https://opensubsonic.github.io/docs/responses/artistid3/
type artist struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// CoverArt is the ID of the cover image (optional).
	// Gonic sends the artist ID for an image from Last.fm, and otherwise the ID of an album of the artist.
	CoverArt string `json:"coverArt"`
}

// album is an album in the music library.
//
// See: https://opensubsonic.github.io/docs/responses/albumid3/
type album struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Artist and ArtistID are empty when the server knows no artist of the album.
	Artist   string `json:"artist"`
	ArtistID string `json:"artistId"`
	// CoverArt is the ID of the cover image.
	CoverArt string `json:"coverArt"`
}

// song is a song in the music library.
//
// See: https://opensubsonic.github.io/docs/responses/child/
type song struct {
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

// genre is a genre in the music library. It has no ID: its name identifies it.
//
// See: https://opensubsonic.github.io/docs/responses/genre/
type genre struct {
	Name       string `json:"value"`
	AlbumCount int    `json:"albumCount"`
}

// playlist is a playlist in the music library.
//
// See: https://opensubsonic.github.io/docs/responses/playlist/
type playlist struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// CoverArt is the ID of the cover image (optional).
	// Note:  Gonic sends none.
	CoverArt string `json:"coverArt"`
}

// searchResult3 holds the artists, albums and songs that match a query.
//
// See: https://opensubsonic.github.io/docs/responses/searchresult3/
type searchResult3 struct {
	Artist []artist `json:"artist"`
	Album  []album  `json:"album"`
	Song   []song   `json:"song"`
}

// musicFolder is one of the folders that the server reads its music from.
//
// See: https://opensubsonic.github.io/docs/responses/musicfolder/
type musicFolder struct {
	ID   int    `json:"id"` // a number, where every other ID is a string
	Name string `json:"name"`
}

// directory is a folder below a music folder.
//
// See: https://opensubsonic.github.io/docs/responses/artist/
type directory struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// AlbumCount is the number of directories in the directory (optional).
	// Gonic sends it in the answer of getIndexes. OpenSubsonic does not define the field.
	AlbumCount *int `json:"albumCount"`
	// CoverArt is the ID of the cover image (optional).
	// Gonic sends it in the answer of getIndexes and for each directory in the answer of getMusicDirectory.
	CoverArt string `json:"coverArt"`
}

// musicDirectory is one directory with its content: its directories and its songs,
// each list in the order of the server.
type musicDirectory struct {
	directory
	dirs  []directory
	songs []song
}

// coverArt is a cover image.
type coverArt struct {
	// contentType is the MIME type of the image, without any parameters.
	contentType string
	data        []byte
}

// subsonicError is an error reported by the Subsonic server.
//
// See: https://opensubsonic.github.io/docs/responses/error/
type subsonicError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *subsonicError) Error() string {
	return fmt.Sprintf("error %d: %s", e.Code, e.Message)
}

// Subsonic error codes that gonos handles.
//
// See: https://opensubsonic.github.io/docs/responses/error/
const (
	// codeWrongCredentials indicates a wrong username or password.
	codeWrongCredentials = 40
	// codeNotFound indicates that the requested data does not exist.
	codeNotFound = 70
)

// subsonicClient calls the Subsonic API of one server.
type subsonicClient struct {
	base       *url.URL
	httpClient *http.Client
}

func newSubsonicClient(base *url.URL) *subsonicClient {
	return &subsonicClient{
		base: base,
		httpClient: &http.Client{
			CheckRedirect: func(*http.Request, []*http.Request) error {
				// Do not follow redirects: the URL contains credentials.
				return http.ErrUseLastResponse
			},
		},
	}
}

// ping checks that the server accepts creds.
//
// See: https://opensubsonic.github.io/docs/endpoints/ping/
func (c *subsonicClient) ping(ctx context.Context, creds credentials) error {
	_, err := c.get(ctx, creds, "ping", nil)
	return err
}

// artists returns all artists as one list, in the order of the server.
//
// See: https://opensubsonic.github.io/docs/endpoints/getartists/
func (c *subsonicClient) artists(ctx context.Context, creds credentials) ([]artist, error) {
	resp, err := c.get(ctx, creds, "getArtists", nil)
	if err != nil {
		return nil, err
	}
	var all []artist
	for _, index := range resp.Artists.Index {
		all = append(all, index.Artist...)
	}
	return all, nil
}

// artist returns the artist with the given ID.
//
// See: https://opensubsonic.github.io/docs/endpoints/getartist/
func (c *subsonicClient) artist(ctx context.Context, creds credentials, artistID string) (artist, error) {
	resp, err := c.get(ctx, creds, "getArtist", url.Values{"id": {artistID}})
	if err != nil {
		return artist{}, err
	}

	if resp.Artist.ID == "" {
		return artist{}, errors.New("subsonic getArtist: no artist in the response")
	}
	return resp.Artist.artist, nil
}

// artistAlbums returns the albums of the artist with the given ID, in the order of the server.
//
// See: https://opensubsonic.github.io/docs/endpoints/getartist/
func (c *subsonicClient) artistAlbums(ctx context.Context, creds credentials, artistID string) ([]album, error) {
	resp, err := c.get(ctx, creds, "getArtist", url.Values{"id": {artistID}})
	if err != nil {
		return nil, err
	}
	return resp.Artist.Album, nil
}

// album returns the album with the given ID.
//
// See: https://opensubsonic.github.io/docs/endpoints/getalbum/
func (c *subsonicClient) album(ctx context.Context, creds credentials, albumID string) (album, error) {
	resp, err := c.get(ctx, creds, "getAlbum", url.Values{"id": {albumID}})
	if err != nil {
		return album{}, err
	}

	if resp.Album.ID == "" {
		return album{}, errors.New("subsonic getAlbum: no album in the response")
	}
	return resp.Album.album, nil
}

// albumSongs returns the songs of the album with the given ID, in the order of the server.
//
// See: https://opensubsonic.github.io/docs/endpoints/getalbum/
func (c *subsonicClient) albumSongs(ctx context.Context, creds credentials, albumID string) ([]song, error) {
	resp, err := c.get(ctx, creds, "getAlbum", url.Values{"id": {albumID}})
	if err != nil {
		return nil, err
	}
	return resp.Album.Song, nil
}

// song returns the song with the given ID.
//
// See: https://opensubsonic.github.io/docs/endpoints/getsong/
func (c *subsonicClient) song(ctx context.Context, creds credentials, songID string) (song, error) {
	resp, err := c.get(ctx, creds, "getSong", url.Values{"id": {songID}})
	if err != nil {
		return song{}, err
	}

	if resp.Song.ID == "" {
		return song{}, errors.New("subsonic getSong: no song in the response")
	}
	return resp.Song, nil
}

// albumList selects one album list of getAlbumList2.
type albumList struct {
	listType string // such as "newest"
	genre    string // only for the list type "byGenre"
}

// albums returns one page of the given album list:
// at most size albums, from offset on.
// A Subsonic server sends at most 500 albums per call.
//
// See: https://opensubsonic.github.io/docs/endpoints/getalbumlist2/
func (c *subsonicClient) albums(ctx context.Context, creds credentials, list albumList, offset, size int) ([]album, error) {
	if size <= 0 {
		return nil, nil
	}
	params := url.Values{
		"type":   {list.listType},
		"size":   {strconv.Itoa(size)},
		"offset": {strconv.Itoa(offset)},
	}
	if list.genre != "" {
		params.Set("genre", list.genre)
	}
	resp, err := c.get(ctx, creds, "getAlbumList2", params)
	if err != nil {
		return nil, err
	}

	albums := resp.AlbumList2.Album
	return albums[:min(len(albums), size)], nil
}

// albumCount returns the number of albums in the given album list.
// The server reports no total, so the caller gives the range that holds it: lo to hi.
// albumCount asks for the album in the middle of the range, and each answer halves the range.
func (c *subsonicClient) albumCount(ctx context.Context, creds credentials, list albumList, lo, hi int) (int, error) {
	for lo < hi {
		mid := lo + (hi-lo)/2
		albums, err := c.albums(ctx, creds, list, mid, 1)
		if err != nil {
			return 0, err
		}
		// No album at the position mid: the list has at most mid albums.
		if len(albums) == 0 {
			hi = mid
			continue
		}
		lo = mid + 1
	}
	return lo, nil
}

// genres returns all genres, in the order of the server.
//
// See: https://opensubsonic.github.io/docs/endpoints/getgenres/
func (c *subsonicClient) genres(ctx context.Context, creds credentials) ([]genre, error) {
	resp, err := c.get(ctx, creds, "getGenres", nil)
	if err != nil {
		return nil, err
	}
	return resp.Genres.Genre, nil
}

// playlists returns the playlists that the user can play, in the order of the server.
//
// See: https://opensubsonic.github.io/docs/endpoints/getplaylists/
func (c *subsonicClient) playlists(ctx context.Context, creds credentials) ([]playlist, error) {
	resp, err := c.get(ctx, creds, "getPlaylists", nil)
	if err != nil {
		return nil, err
	}
	return resp.Playlists.Playlist, nil
}

// playlistSongs returns the songs of the playlist with the given ID, in the order of the playlist.
//
// See: https://opensubsonic.github.io/docs/endpoints/getplaylist/
func (c *subsonicClient) playlistSongs(ctx context.Context, creds credentials, playlistID string) ([]song, error) {
	resp, err := c.get(ctx, creds, "getPlaylist", url.Values{"id": {playlistID}})
	if err != nil {
		return nil, err
	}
	return resp.Playlist.Entry, nil
}

// searchArtists returns the first artists that match the query, at most count of them.
func (c *subsonicClient) searchArtists(ctx context.Context, creds credentials, query string, count int) ([]artist, error) {
	result, err := c.search(ctx, creds, query, "artist", count)
	return result.Artist, err
}

// searchAlbums returns the first albums that match the query, at most count of them.
func (c *subsonicClient) searchAlbums(ctx context.Context, creds credentials, query string, count int) ([]album, error) {
	result, err := c.search(ctx, creds, query, "album", count)
	return result.Album, err
}

// searchSongs returns the first songs that match the query, at most count of them.
func (c *subsonicClient) searchSongs(ctx context.Context, creds credentials, query string, count int) ([]song, error) {
	result, err := c.search(ctx, creds, query, "song", count)
	return result.Song, err
}

// search returns the first items of one kind that match the query, at most count of them.
// kind is "artist", "album" or "song".
// The counts of the other two kinds are 0, so the server sends one kind only.
//
// See: https://opensubsonic.github.io/docs/endpoints/search3/
func (c *subsonicClient) search(ctx context.Context, creds credentials, query, kind string, count int) (searchResult3, error) {
	if count <= 0 {
		return searchResult3{}, nil
	}
	params := url.Values{
		"query":       {query},
		"artistCount": {"0"},
		"albumCount":  {"0"},
		"songCount":   {"0"},
	}
	params.Set(kind+"Count", strconv.Itoa(count))
	resp, err := c.get(ctx, creds, "search3", params)
	if err != nil {
		return searchResult3{}, err
	}

	// No list has more items than count, also when the server sends more.
	result := resp.SearchResult3
	result.Artist = result.Artist[:min(len(result.Artist), count)]
	result.Album = result.Album[:min(len(result.Album), count)]
	result.Song = result.Song[:min(len(result.Song), count)]
	return result, nil
}

// musicFolders returns the music folders, in the order of the server.
//
// See: https://opensubsonic.github.io/docs/endpoints/getmusicfolders/
func (c *subsonicClient) musicFolders(ctx context.Context, creds credentials) ([]musicFolder, error) {
	resp, err := c.get(ctx, creds, "getMusicFolders", nil)
	if err != nil {
		return nil, err
	}
	return resp.MusicFolders.MusicFolder, nil
}

// musicFolderDirectories returns the directories at the top level of the music folder
// with the given ID, as one list, in the order of the server.
//
// See: https://opensubsonic.github.io/docs/endpoints/getindexes/
func (c *subsonicClient) musicFolderDirectories(ctx context.Context, creds credentials, musicFolderID int) ([]directory, error) {
	params := url.Values{"musicFolderId": {strconv.Itoa(musicFolderID)}}
	resp, err := c.get(ctx, creds, "getIndexes", params)
	if err != nil {
		return nil, err
	}
	var all []directory
	for _, index := range resp.Indexes.Index {
		all = append(all, index.Artist...)
	}
	return all, nil
}

// directoryContent returns the directory with the given ID and its content.
//
// See: https://opensubsonic.github.io/docs/endpoints/getmusicdirectory/
func (c *subsonicClient) directoryContent(ctx context.Context, creds credentials, directoryID string) (musicDirectory, error) {
	resp, err := c.get(ctx, creds, "getMusicDirectory", url.Values{"id": {directoryID}})
	if err != nil {
		return musicDirectory{}, err
	}

	if resp.Directory.ID == "" {
		return musicDirectory{}, errors.New("subsonic getMusicDirectory: no directory in the response")
	}
	d := musicDirectory{directory: resp.Directory.directory}
	for _, child := range resp.Directory.Child {
		if child.IsDir {
			d.dirs = append(d.dirs, directory{ID: child.ID, Name: child.Title, CoverArt: child.CoverArt})
			continue
		}
		d.songs = append(d.songs, child.song)
	}
	return d, nil
}

// streamStatuses are the HTTP statuses of a stream that a player can use.
var streamStatuses = []int{
	http.StatusOK,                           // The whole song
	http.StatusPartialContent,               // A part of the song
	http.StatusRequestedRangeNotSatisfiable, // A range that the song does not have
}

// stream opens the audio stream of the song with the given ID.
// byteRange is the value of a Range header, or empty for the whole song.
// The caller must close the body of the response.
// The call has no time limit, because a song plays longer than subsonicTimeout.
//
// See: https://opensubsonic.github.io/docs/endpoints/stream/
func (c *subsonicClient) stream(ctx context.Context, creds credentials, songID, byteRange string) (*http.Response, error) {
	req, err := c.newRequest(ctx, creds, "stream", url.Values{"id": {songID}})
	if err != nil {
		return nil, fmt.Errorf("subsonic stream: %w", err)
	}

	// Ask the server to send the audio as-is, without any content encoding/compression.
	req.Header.Set("Accept-Encoding", "identity")
	if byteRange != "" {
		req.Header.Set("Range", byteRange)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("subsonic stream: %w", withoutURL(err))
	}
	if !slices.Contains(streamStatuses, resp.StatusCode) {
		resp.Body.Close()
		return nil, fmt.Errorf("subsonic stream: HTTP status %s", resp.Status)
	}
	// Servers report an error with status 200 and a JSON document in place of the audio.
	if isJSON(resp.Header) {
		defer resp.Body.Close()
		if _, err := decodeResponse(resp.Body); err != nil {
			return nil, fmt.Errorf("subsonic stream: %w", err)
		}
		return nil, errors.New("subsonic stream: JSON document in place of audio")
	}
	return resp, nil
}

// isJSON reports whether a response with the header h holds a JSON document.
func isJSON(h http.Header) bool {
	mediaType, _, _ := mime.ParseMediaType(h.Get("Content-Type"))
	return mediaType == "application/json"
}

// coverArt gets the cover image with the given ID.
// The server scales the image to size pixels.
//
// See: https://opensubsonic.github.io/docs/endpoints/getcoverart/
func (c *subsonicClient) coverArt(ctx context.Context, creds credentials, coverArtID string, size int) (coverArt, error) {
	art, err := c.fetchCoverArt(ctx, creds, coverArtID, size)
	if err != nil {
		return coverArt{}, fmt.Errorf("subsonic getCoverArt: %w", err)
	}
	return art, nil
}

func (c *subsonicClient) fetchCoverArt(ctx context.Context, creds credentials, coverArtID string, size int) (coverArt, error) {
	// The time limit includes the read of the image.
	ctx, cancel := context.WithTimeout(ctx, subsonicTimeout)
	defer cancel()

	params := url.Values{"id": {coverArtID}, "size": {strconv.Itoa(size)}}
	req, err := c.newRequest(ctx, creds, "getCoverArt", params)
	if err != nil {
		return coverArt{}, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return coverArt{}, withoutURL(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return coverArt{}, fmt.Errorf("HTTP status %s", resp.Status)
	}
	// Servers report an error with status 200 and a JSON document in place of the image.
	if isJSON(resp.Header) {
		if _, err := decodeResponse(resp.Body); err != nil {
			return coverArt{}, err
		}
		return coverArt{}, errors.New("JSON document in place of an image")
	}
	mediaType, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if !strings.HasPrefix(mediaType, "image/") {
		return coverArt{}, fmt.Errorf("content type %q, want an image", mediaType)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, subsonicMaxCoverArtSize+1))
	if err != nil {
		return coverArt{}, err
	}
	if len(data) > subsonicMaxCoverArtSize {
		return coverArt{}, fmt.Errorf("image exceeds %d bytes", subsonicMaxCoverArtSize)
	}
	return coverArt{contentType: mediaType, data: data}, nil
}

// nowPlaying tells the server that the user plays the song with the given ID.
// submission=false makes it a "now playing" notification, not a finished play.
//
// See: https://opensubsonic.github.io/docs/endpoints/scrobble/
func (c *subsonicClient) nowPlaying(ctx context.Context, creds credentials, songID string) error {
	urlValues := url.Values{"id": {songID}, "submission": {"false"}}
	_, err := c.get(ctx, creds, "scrobble", urlValues)
	return err
}

// scrobble tells the server that the user played the song with the given ID, from playedAt on.
// submission=true makes it a finished play: the server counts it and can pass it on, for example to Last.fm.
// Without the time, Gonic takes the time of the call, which is the end of the play.
//
// See: https://opensubsonic.github.io/docs/endpoints/scrobble/
func (c *subsonicClient) scrobble(ctx context.Context, creds credentials, songID string, playedAt time.Time) error {
	urlValues := url.Values{
		"id":         {songID},
		"submission": {"true"},
		"time":       {strconv.FormatInt(playedAt.UnixMilli(), 10)},
	}
	_, err := c.get(ctx, creds, "scrobble", urlValues)
	return err
}

// star marks the song with the given ID as a favorite of the user.
//
// See: https://opensubsonic.github.io/docs/endpoints/star/
func (c *subsonicClient) star(ctx context.Context, creds credentials, songID string) error {
	_, err := c.get(ctx, creds, "star", url.Values{"id": {songID}})
	return err
}

// unstar removes the mark that star sets.
//
// See: https://opensubsonic.github.io/docs/endpoints/unstar/
func (c *subsonicClient) unstar(ctx context.Context, creds credentials, songID string) error {
	_, err := c.get(ctx, creds, "unstar", url.Values{"id": {songID}})
	return err
}

// get calls an API endpoint as the user in creds.
func (c *subsonicClient) get(ctx context.Context, creds credentials, endpoint string, params url.Values) (*subsonicResponse, error) {
	resp, err := c.do(ctx, creds, endpoint, params)
	if err != nil {
		return nil, fmt.Errorf("subsonic %s: %w", endpoint, err)
	}
	return resp, nil
}

func (c *subsonicClient) do(ctx context.Context, creds credentials, endpoint string, params url.Values) (*subsonicResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, subsonicTimeout)
	defer cancel()

	req, err := c.newRequest(ctx, creds, endpoint, params)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, withoutURL(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP status %s", resp.Status)
	}
	return decodeResponse(resp.Body)
}

// decodeResponse reads the JSON document of an API response from r.
// If the document reports an error, decodeResponse returns it as a *subsonicError.
func decodeResponse(r io.Reader) (*subsonicResponse, error) {
	// Reading up to the end lets the connection be reused.
	data, err := io.ReadAll(io.LimitReader(r, subsonicMaxResponseSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > subsonicMaxResponseSize {
		return nil, fmt.Errorf("response exceeds %d bytes", subsonicMaxResponseSize)
	}
	var body struct {
		Response subsonicResponse `json:"subsonic-response"`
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

// newRequest returns a GET request for an API endpoint, as the user in creds.
func (c *subsonicClient) newRequest(ctx context.Context, creds credentials, endpoint string, params url.Values) (*http.Request, error) {
	// The login is copied last, so that params cannot replace it.
	query := url.Values{}
	maps.Copy(query, params)
	maps.Copy(query, creds.query())

	// JoinPath returns a copy: the base URL is shared by all requests.
	u := c.base.JoinPath("rest", endpoint)
	u.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, withoutURL(err)
	}
	return req, nil
}

// withoutURL removes the request URL from an error of net/http.
// The URL holds the credentials, and errors end up in the log.
func withoutURL(err error) error {
	urlErr, ok := errors.AsType[*url.Error](err)
	if !ok {
		return err
	}
	return urlErr.Err
}
