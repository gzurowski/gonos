package main

import (
	"cmp"
	"context"
	"encoding/xml"
	"log/slog"
	"slices"
	"strconv"
	"strings"

	"github.com/gzurowski/gonos/internal/smapi"
	"github.com/gzurowski/gonos/internal/subsonic"
)

// maxPageSize is the largest page that Sonos S2 accepts.
//
// See: https://docs.sonos.com/docs/add-pagination
const maxPageSize = 100

// maxAlbumListSize is the largest number of albums that gonos shows of one album list.
// It limits the search for the end of a list to 20 calls.
const maxAlbumListSize = 1_000_000

// maxIDLength is the longest ID that a getMetadata request can hold, by the Sonos docs.
// An item with a longer ID could not be opened, so genreList and playlistList leave it out.
// gonos counts bytes, which is the strict reading of the limit.
//
// See: https://docs.sonos.com/docs/getmetadata
const maxIDLength = 128

// itemType tells the Sonos app what an item is and how to show it.
//
// See: https://docs.sonos.com/docs/smapi-object-types
type itemType string

const (
	itemContainer itemType = "container" // a generic list
	itemAlbumList itemType = "albumList" // albums by different artists
	itemArtist    itemType = "artist"    // an artist, which opens their albums
	itemAlbum     itemType = "album"     // an album, which opens its tracks
	itemPlaylist  itemType = "playlist"  // a playlist, which opens its tracks
	itemTrack     itemType = "track"     // a track, which can be played
	itemSearch    itemType = "search"    // a search category, only in the list with the ID "search"
)

// getMetadataResponse represents the response from the getMetadata API.
// It contains one page of a list.
//
// See: https://docs.sonos.com/docs/getmetadata
type getMetadataResponse struct {
	XMLName xml.Name  `xml:"http://www.sonos.com/Services/1.1 getMetadataResponse"`
	Result  mediaList `xml:"getMetadataResult"`
}

// mediaList is one page of a list. Its items are tracks, containers, or both.
// The elements go out in the order of the fields. The Sonos schema fixes the order
// of the first three and leaves the order of the items open. The tracks come first,
// so a track has the same position as in the flat list of getMetadataRecursive.
type mediaList struct {
	Index       int               `xml:"index"` // position of the first item in the whole list
	Count       int               `xml:"count"` // items in this page
	Total       int               `xml:"total"` // items in the whole list
	Metadata    []mediaMetadata   `xml:"mediaMetadata"`
	Collections []mediaCollection `xml:"mediaCollection"`
}

// mediaCollection is an item that the user can open, such as a menu entry.
// The Sonos schema has more elements. The first three are the required ones.
type mediaCollection struct {
	ID       string   `xml:"id"`
	ItemType itemType `xml:"itemType"`
	Title    string   `xml:"title"`
	// Artist and ArtistID name the artist of an album (optional).
	Artist   string `xml:"artist,omitempty"`
	ArtistID string `xml:"artistId,omitempty"`
	// CanPlay lets the user play the collection as a whole (optional).
	// Sonos then asks for all tracks below the collection, so Gonos sets it only for a collection that opens tracks.
	CanPlay bool `xml:"canPlay,omitempty"`
	// AlbumArtURI is the URL of the cover image (optional).
	//
	// See: https://docs.sonos.com/docs/add-album-art
	AlbumArtURI string `xml:"albumArtURI,omitempty"`
}

// mediaMetadata is an item that the user can play, such as a track.
// The Sonos schema has more elements.
type mediaMetadata struct {
	ID       string   `xml:"id"`
	ItemType itemType `xml:"itemType"`
	Title    string   `xml:"title"`
	// MimeType is the format of the audio, such as 'audio/flac'.
	MimeType string        `xml:"mimeType"`
	Track    trackMetadata `xml:"trackMetadata"`
	// Optional elements follow:
	// Properties are the values of the item that can change.
	// All of them are in one 'dynamic' element.
	Properties []property `xml:"dynamic>property"`
}

// property is a value with a name, such as the rating of a track.
type property struct {
	Name  string `xml:"name"`
	Value string `xml:"value"`
}

// trackMetadata describes a track.
// The Sonos schema leaves all elements optional.
type trackMetadata struct {
	// ArtistID and AlbumID let the Sonos app offer the artist and the album of the track.
	//
	// See: https://docs.sonos.com/sonos-demo/docs/album-artist
	ArtistID string `xml:"artistId,omitempty"`
	Artist   string `xml:"artist,omitempty"`
	AlbumID  string `xml:"albumId,omitempty"`
	Album    string `xml:"album,omitempty"`
	// Duration is the length of the track in seconds.
	Duration    int    `xml:"duration,omitempty"`
	AlbumArtURI string `xml:"albumArtURI,omitempty"`
	TrackNumber int    `xml:"trackNumber,omitempty"`
}

// rootMenu is the list that Sonos shows when the user opens gonos.
// The part of an ID after "albums:" is a list type of the Subsonic call getAlbumList2.
//
// See: https://opensubsonic.github.io/docs/endpoints/getalbumlist2/
var rootMenu = []mediaCollection{
	{ID: "artists", ItemType: itemContainer, Title: "Artists"},
	{ID: "albums:alphabeticalByName", ItemType: itemAlbumList, Title: "Albums"},
	{ID: "albums:random", ItemType: itemAlbumList, Title: "Random"},
	{ID: "albums:starred", ItemType: itemAlbumList, Title: "Favourites"},
	{ID: "albums:highest", ItemType: itemAlbumList, Title: "Top Rated"},
	{ID: "albums:newest", ItemType: itemAlbumList, Title: "Recently Added"},
	{ID: "albums:recent", ItemType: itemAlbumList, Title: "Recently Played"},
	{ID: "albums:frequent", ItemType: itemAlbumList, Title: "Most Played"},
	{ID: "playlists", ItemType: itemContainer, Title: "Playlists"},
	{ID: "genres", ItemType: itemContainer, Title: "Genres"},
	{ID: "folders", ItemType: itemContainer, Title: "Folders"},
}

// albumListTypes are the list types of getAlbumList2 that gonos reads page by page.
// An ID with any other type is not found. The list "albums:random" is read in one call.
var albumListTypes = map[string]bool{
	"alphabeticalByName": true,
	"starred":            true,
	"highest":            true,
	"newest":             true,
	"recent":             true,
	"frequent":           true,
}

// getMetadata returns one page of the list with the given ID,
// read from Subsonic as the user in creds.
//
// See: https://docs.sonos.com/docs/getmetadata
func (s *server) getMetadata(ctx context.Context, creds subsonic.Credentials, id string, index, count int) (getMetadataResponse, error) {
	l, err := s.listPage(ctx, creds, id, index, count)
	if err != nil {
		return getMetadataResponse{}, subsonicFault(err)
	}
	return getMetadataResponse{Result: l}, nil
}

// getMetadataRecursive returns one page of the tracks below the item with the given ID.
// Sonos sets the flag "recursive" to get the tracks of an item that it plays as a whole.
// A directory also lists directories, which are left out. Every other list goes out as it is.
//
// See: https://docs.sonos.com/docs/getmetadata
func (s *server) getMetadataRecursive(ctx context.Context, creds subsonic.Credentials, id string, index, count int) (getMetadataResponse, error) {
	directoryID, ok := strings.CutPrefix(id, "directory:")
	if !ok || directoryID == "" {
		return s.getMetadata(ctx, creds, id, index, count)
	}
	l, err := s.directoryTrackList(ctx, creds, directoryID)
	if err != nil {
		return getMetadataResponse{}, subsonicFault(err)
	}
	return getMetadataResponse{Result: page(l, index, count)}, nil
}

// getMediaMetadataResponse represents the response from the getMediaMetadata API.
// It contains one track.
//
// See: https://docs.sonos.com/docs/getmediametadata
type getMediaMetadataResponse struct {
	XMLName xml.Name      `xml:"http://www.sonos.com/Services/1.1 getMediaMetadataResponse"`
	Result  mediaMetadata `xml:"getMediaMetadataResult"`
}

// getMediaMetadata returns the track with the given ID.
// The player asks for it when it plays the track.
//
// See: https://docs.sonos.com/docs/getmediametadata
func (s *server) getMediaMetadata(ctx context.Context, creds subsonic.Credentials, id string) (getMediaMetadataResponse, error) {
	item, err := s.track(ctx, creds, id)
	if err != nil {
		return getMediaMetadataResponse{}, err
	}
	return getMediaMetadataResponse{Result: item}, nil
}

// getExtendedMetadataResponse represents the response from the getExtendedMetadata API.
// It contains one item.
//
// See: https://docs.sonos.com/docs/getextendedmetadata
type getExtendedMetadataResponse struct {
	XMLName xml.Name         `xml:"http://www.sonos.com/Services/1.1 getExtendedMetadataResponse"`
	Result  extendedMetadata `xml:"getExtendedMetadataResult"`
}

// extendedMetadata is one item that the Sonos app shows more information about.
// The Sonos schema allows only one of the two elements.
type extendedMetadata struct {
	Collection *mediaCollection `xml:"mediaCollection"`
	Metadata   *mediaMetadata   `xml:"mediaMetadata"`
}

// getExtendedMetadata returns the artist, the album, the directory or the track with the given ID.
// The Sonos app asks for it to show more information about an item.
//
// See: https://docs.sonos.com/docs/getextendedmetadata
func (s *server) getExtendedMetadata(ctx context.Context, creds subsonic.Credentials, id string) (getExtendedMetadataResponse, error) {
	item, err := s.extendedItem(ctx, creds, id)
	if err != nil {
		return getExtendedMetadataResponse{}, err
	}
	return getExtendedMetadataResponse{Result: item}, nil
}

// extendedItem returns the item with the given ID.
// An ID that is not the ID of an artist, an album or a directory must be the ID of a track.
func (s *server) extendedItem(ctx context.Context, creds subsonic.Credentials, id string) (extendedMetadata, error) {
	if artistID, ok := strings.CutPrefix(id, "artist:"); ok && artistID != "" {
		return s.extendedArtist(ctx, creds, artistID)
	}
	if albumID, ok := strings.CutPrefix(id, "album:"); ok && albumID != "" {
		return s.extendedAlbum(ctx, creds, albumID)
	}
	if directoryID, ok := strings.CutPrefix(id, "directory:"); ok && directoryID != "" {
		return s.extendedDirectory(ctx, creds, directoryID)
	}
	item, err := s.track(ctx, creds, id)
	if err != nil {
		return extendedMetadata{}, err
	}
	return extendedMetadata{Metadata: &item}, nil
}

// extendedArtist returns the item of the artist with the given Subsonic ID.
func (s *server) extendedArtist(ctx context.Context, creds subsonic.Credentials, artistID string) (extendedMetadata, error) {
	a, err := s.subsonic.Artist(ctx, creds, artistID)
	if err != nil {
		return extendedMetadata{}, subsonicFault(err)
	}
	return extendedMetadata{Collection: new(s.artistItem(creds, a))}, nil
}

// extendedAlbum returns the item of the album with the given Subsonic ID.
func (s *server) extendedAlbum(ctx context.Context, creds subsonic.Credentials, albumID string) (extendedMetadata, error) {
	a, err := s.subsonic.Album(ctx, creds, albumID)
	if err != nil {
		return extendedMetadata{}, subsonicFault(err)
	}
	return extendedMetadata{Collection: new(s.albumItem(creds, a))}, nil
}

// extendedDirectory returns the item of the directory with the given Subsonic ID.
// As in a list below the first level, a directory with tracks of its own is an album.
func (s *server) extendedDirectory(ctx context.Context, creds subsonic.Credentials, directoryID string) (extendedMetadata, error) {
	d, err := s.subsonic.DirectoryContent(ctx, creds, directoryID)
	if err != nil {
		return extendedMetadata{}, subsonicFault(err)
	}
	item := s.directoryItem(creds, d.Directory)
	if len(d.Songs) > 0 {
		item = s.directoryAlbumItem(creds, item, d.Songs[0])
	}
	return extendedMetadata{Collection: &item}, nil
}

// track returns the item of the track with the given ID, read from Subsonic as the user in creds.
// Only "track:" + a Subsonic ID is the ID of a track.
func (s *server) track(ctx context.Context, creds subsonic.Credentials, id string) (mediaMetadata, error) {
	songID, ok := strings.CutPrefix(id, "track:")
	if !ok || songID == "" {
		return mediaMetadata{}, smapi.ErrItemNotFound
	}
	sg, err := s.subsonic.Song(ctx, creds, songID)
	if err != nil {
		return mediaMetadata{}, subsonicFault(err)
	}
	return s.trackItem(creds, sg), nil
}

// listPage returns the page of the list with the given ID that a request asks for.
// An album list can be very long, so Subsonic cuts its page.
// gonos reads every other list as a whole and cuts the page itself.
// A directory needs more calls, but only for the items in its page.
func (s *server) listPage(ctx context.Context, creds subsonic.Credentials, id string, index, count int) (mediaList, error) {
	if listType, ok := strings.CutPrefix(id, "albums:"); ok && albumListTypes[listType] {
		return s.albumListPage(ctx, creds, subsonic.AlbumList{Type: listType}, index, count)
	}
	if name, ok := strings.CutPrefix(id, "genre:"); ok && name != "" {
		return s.albumListPage(ctx, creds, subsonic.AlbumList{Type: "byGenre", Genre: name}, index, count)
	}
	if directoryID, ok := strings.CutPrefix(id, "directory:"); ok && directoryID != "" {
		return s.directoryListPage(ctx, creds, directoryID, index, count)
	}
	l, err := s.list(ctx, creds, id)
	if err != nil {
		return mediaList{}, err
	}
	return page(l, index, count), nil
}

// list returns the whole list with the given ID.
// Only its items are set: page adds the numbers.
func (s *server) list(ctx context.Context, creds subsonic.Credentials, id string) (mediaList, error) {
	switch id {
	case "root":
		return mediaList{Collections: rootMenu}, nil
	case "search":
		return mediaList{Collections: searchMenu}, nil
	case "artists":
		return s.artistList(ctx, creds)
	case "albums:random":
		return s.randomAlbumList(ctx, creds)
	case "playlists":
		return s.playlistList(ctx, creds)
	case "genres":
		return s.genreList(ctx, creds)
	case "folders":
		return s.musicFolderList(ctx, creds)
	}
	if artistID, ok := strings.CutPrefix(id, "artist:"); ok && artistID != "" {
		return s.artistAlbumList(ctx, creds, artistID)
	}
	if albumID, ok := strings.CutPrefix(id, "album:"); ok && albumID != "" {
		return s.albumTrackList(ctx, creds, albumID)
	}
	if playlistID, ok := strings.CutPrefix(id, "playlist:"); ok && playlistID != "" {
		return s.playlistTrackList(ctx, creds, playlistID)
	}
	if musicFolderID, ok := parseMusicFolderID(id); ok {
		return s.musicFolderDirectoryList(ctx, creds, musicFolderID)
	}
	return mediaList{}, smapi.ErrItemNotFound
}

// artistList returns the artists of the user.
// Subsonic has no pages for artists, so every page reads the whole list.
func (s *server) artistList(ctx context.Context, creds subsonic.Credentials) (mediaList, error) {
	artists, err := s.subsonic.Artists(ctx, creds)
	if err != nil {
		return mediaList{}, err
	}
	return mediaList{Collections: s.artistItems(creds, artists)}, nil
}

// artistItems returns one item for each artist.
func (s *server) artistItems(creds subsonic.Credentials, artists []subsonic.Artist) []mediaCollection {
	items := make([]mediaCollection, len(artists))
	for i, a := range artists {
		items[i] = s.artistItem(creds, a)
	}
	return items
}

// artistItem returns the item for an artist.
// It opens with the ID "artist:" + the Subsonic ID of the artist.
func (s *server) artistItem(creds subsonic.Credentials, a subsonic.Artist) mediaCollection {
	return mediaCollection{
		ID:          "artist:" + a.ID,
		ItemType:    itemArtist,
		Title:       a.Name,
		AlbumArtURI: s.artURI(creds, a.CoverArt),
	}
}

// artistAlbumList returns the albums of the artist with the given Subsonic ID.
func (s *server) artistAlbumList(ctx context.Context, creds subsonic.Credentials, artistID string) (mediaList, error) {
	albums, err := s.subsonic.ArtistAlbums(ctx, creds, artistID)
	if err != nil {
		return mediaList{}, err
	}
	return mediaList{Collections: s.albumItems(creds, albums)}, nil
}

// randomAlbumList returns at most maxPageSize random albums.
// Each call to Subsonic returns other albums, so the result of one call is the whole list.
func (s *server) randomAlbumList(ctx context.Context, creds subsonic.Credentials) (mediaList, error) {
	albums, err := s.subsonic.Albums(ctx, creds, subsonic.AlbumList{Type: "random"}, 0, maxPageSize)
	if err != nil {
		return mediaList{}, err
	}
	return mediaList{Collections: s.albumItems(creds, albums)}, nil
}

// albumListPage returns one page of the given album list.
// Subsonic reports no total, so the page is followed by a search for the end of the list.
func (s *server) albumListPage(ctx context.Context, creds subsonic.Credentials, list subsonic.AlbumList, index, count int) (mediaList, error) {
	index, count = max(index, 0), min(max(count, 0), maxPageSize)
	// The response repeats the index of the request. Only the offset that Subsonic gets has a limit.
	// Within these limits, sums with the offset cannot overflow.
	offset := min(index, maxAlbumListSize)
	albums, err := s.subsonic.Albums(ctx, creds, list, offset, min(count, maxAlbumListSize-offset))
	if err != nil {
		return mediaList{}, err
	}

	// The total is in the range lo to hi. A page with albums raises lo to its end.
	// A page that is not full ends the list, so it lowers hi to the same number.
	end := offset + len(albums)
	lo, hi := 0, maxAlbumListSize
	if len(albums) > 0 {
		lo = end
	}
	if len(albums) < count {
		hi = end
	}
	total, err := s.subsonic.AlbumCount(ctx, creds, list, lo, hi)
	if err != nil {
		return mediaList{}, err
	}
	return mediaList{Index: index, Count: len(albums), Total: total, Collections: s.albumItems(creds, albums)}, nil
}

// albumItems returns one item for each album.
func (s *server) albumItems(creds subsonic.Credentials, albums []subsonic.Album) []mediaCollection {
	items := make([]mediaCollection, len(albums))
	for i, a := range albums {
		items[i] = s.albumItem(creds, a)
	}
	return items
}

// albumItem returns the item for an album.
// It opens with the ID "album:" + the Subsonic ID of the album.
// The cover URL is for the user in creds.
func (s *server) albumItem(creds subsonic.Credentials, a subsonic.Album) mediaCollection {
	return mediaCollection{
		ID:          "album:" + a.ID,
		ItemType:    itemAlbum,
		Title:       a.Name,
		Artist:      a.Artist,
		ArtistID:    prefixedID("artist:", a.ArtistID),
		CanPlay:     true,
		AlbumArtURI: s.artURI(creds, a.CoverArt),
	}
}

// genreList returns the genres that have albums, sorted by name.
// Each one opens with the ID "genre:" + its name.
func (s *server) genreList(ctx context.Context, creds subsonic.Credentials) (mediaList, error) {
	genres, err := s.subsonic.Genres(ctx, creds)
	if err != nil {
		return mediaList{}, err
	}
	slices.SortStableFunc(genres, func(a, b subsonic.Genre) int {
		return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	var items []mediaCollection
	for _, g := range genres {
		id := "genre:" + g.Name
		// The name comes from the tags of the music files, so it can have any length.
		if g.Name == "" || g.AlbumCount <= 0 || len(id) > maxIDLength {
			continue
		}
		items = append(items, mediaCollection{ID: id, ItemType: itemAlbumList, Title: g.Name})
	}
	return mediaList{Collections: items}, nil
}

// albumTrackList returns the tracks of the album with the given Subsonic ID.
func (s *server) albumTrackList(ctx context.Context, creds subsonic.Credentials, albumID string) (mediaList, error) {
	songs, err := s.subsonic.AlbumSongs(ctx, creds, albumID)
	if err != nil {
		return mediaList{}, err
	}
	return mediaList{Metadata: s.trackItems(creds, songs)}, nil
}

// playlistList returns the playlists that the user can play, in the order of the server.
// Each one opens with the ID "playlist:" + its Subsonic ID.
func (s *server) playlistList(ctx context.Context, creds subsonic.Credentials) (mediaList, error) {
	playlists, err := s.subsonic.Playlists(ctx, creds)
	if err != nil {
		return mediaList{}, err
	}
	var items []mediaCollection
	for _, p := range playlists {
		id := "playlist:" + p.ID
		// Gonic builds the ID from the file name of the playlist, so it can have any length.
		if len(id) > maxIDLength {
			continue
		}
		items = append(items, mediaCollection{
			ID:          id,
			ItemType:    itemPlaylist,
			Title:       p.Name,
			CanPlay:     true,
			AlbumArtURI: s.artURI(creds, p.CoverArt),
		})
	}
	return mediaList{Collections: items}, nil
}

// playlistTrackList returns the tracks of the playlist with the given Subsonic ID.
// Subsonic has no pages for a playlist, so every page reads the whole playlist.
func (s *server) playlistTrackList(ctx context.Context, creds subsonic.Credentials, playlistID string) (mediaList, error) {
	songs, err := s.subsonic.PlaylistSongs(ctx, creds, playlistID)
	if err != nil {
		return mediaList{}, err
	}
	return mediaList{Metadata: s.trackItems(creds, songs)}, nil
}

// musicFolderList returns the music folders, in the order of the server.
// Each one opens with the ID "musicFolder:" + its number.
// A single music folder gives the user no choice, so the list is its directories.
func (s *server) musicFolderList(ctx context.Context, creds subsonic.Credentials) (mediaList, error) {
	folders, err := s.subsonic.MusicFolders(ctx, creds)
	if err != nil {
		return mediaList{}, err
	}
	if len(folders) == 1 {
		return s.musicFolderDirectoryList(ctx, creds, folders[0].ID)
	}
	items := make([]mediaCollection, len(folders))
	for i, f := range folders {
		items[i] = mediaCollection{ID: "musicFolder:" + strconv.Itoa(f.ID), ItemType: itemContainer, Title: f.Name}
	}
	return mediaList{Collections: items}, nil
}

// parseMusicFolderID returns the number in the ID of a music folder: "musicFolder:" + a number.
// Other text after the prefix is not an ID, so it does not reach Subsonic.
func parseMusicFolderID(id string) (int, bool) {
	number, ok := strings.CutPrefix(id, "musicFolder:")
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(number)
	return n, err == nil
}

// musicFolderDirectoryList returns the directories at the top level of the music folder with the given number.
// Subsonic has no pages for them, so every page reads the whole list.
func (s *server) musicFolderDirectoryList(ctx context.Context, creds subsonic.Credentials, musicFolderID int) (mediaList, error) {
	dirs, err := s.subsonic.MusicFolderDirectories(ctx, creds, musicFolderID)
	if err != nil {
		return mediaList{}, err
	}
	return mediaList{Collections: s.directoryItems(creds, dirs)}, nil
}

// directoryList returns the tracks and the directories in the directory with the given Subsonic ID.
// Subsonic has no pages for a directory, so every page reads the whole directory.
func (s *server) directoryList(ctx context.Context, creds subsonic.Credentials, directoryID string) (mediaList, error) {
	d, err := s.subsonic.DirectoryContent(ctx, creds, directoryID)
	if err != nil {
		return mediaList{}, err
	}
	return mediaList{Metadata: s.trackItems(creds, d.Songs), Collections: s.directoryItems(creds, d.Directories)}, nil
}

// directoryTrackList returns the tracks in the directory with the given Subsonic ID, without its directories.
func (s *server) directoryTrackList(ctx context.Context, creds subsonic.Credentials, directoryID string) (mediaList, error) {
	d, err := s.subsonic.DirectoryContent(ctx, creds, directoryID)
	if err != nil {
		return mediaList{}, err
	}
	return mediaList{Metadata: s.trackItems(creds, d.Songs)}, nil
}

// directoryListPage returns the page of the directory with the given Subsonic ID that a request asks for.
// A directory in the page that has tracks of its own goes out as an album.
// Subsonic does not say in a list which directory has tracks, so gonos reads each directory
// of the page: one more call for each, one after the other, and at most maxPageSize.
func (s *server) directoryListPage(ctx context.Context, creds subsonic.Credentials, directoryID string, index, count int) (mediaList, error) {
	l, err := s.directoryList(ctx, creds, directoryID)
	if err != nil {
		return mediaList{}, err
	}
	l = page(l, index, count)
	// All calls share one time limit, so a slow server cannot hold the request for one timeout per directory.
	ctx, cancel := context.WithTimeout(ctx, subsonic.RequestTimeout)
	defer cancel()
	for i, item := range l.Collections {
		// Every container in the list of a directory is a directory.
		d, err := s.subsonic.DirectoryContent(ctx, creds, strings.TrimPrefix(item.ID, "directory:"))
		if err != nil {
			// After the time limit, every further call fails at once, so stop and send the rest as containers.
			slog.Warn("directory kind check failed", "err", err)
			break
		}
		if len(d.Songs) == 0 {
			continue
		}
		l.Collections[i] = s.directoryAlbumItem(creds, item, d.Songs[0])
	}
	return l, nil
}

// directoryItems returns one item for each directory.
func (s *server) directoryItems(creds subsonic.Credentials, dirs []subsonic.Directory) []mediaCollection {
	items := make([]mediaCollection, len(dirs))
	for i, d := range dirs {
		items[i] = s.directoryItem(creds, d)
	}
	return items
}

// directoryItem returns the item for a directory.
// It opens with the ID "directory:" + the Subsonic ID of the directory.
// The Sonos app ignores canPlay on a container, so a directory that can be played is an album.
func (s *server) directoryItem(creds subsonic.Credentials, d subsonic.Directory) mediaCollection {
	item := mediaCollection{
		ID:          "directory:" + d.ID,
		ItemType:    itemContainer,
		Title:       d.Name,
		AlbumArtURI: s.artURI(creds, d.CoverArt),
	}
	// Only the count 0 says that the directory opens tracks and no directories.
	if d.AlbumCount == nil || *d.AlbumCount != 0 {
		return item
	}
	item.ItemType, item.CanPlay = itemAlbum, true
	return item
}

// directoryAlbumItem returns the item of a directory with tracks of its own: an album that the user can play.
// A directory has no artist, so the album gets the artist of its first track.
// Gonic sends no cover for the directory that getMusicDirectory reads, so without a cover,
// the album gets the cover of its first track.
func (s *server) directoryAlbumItem(creds subsonic.Credentials, item mediaCollection, first subsonic.Song) mediaCollection {
	item.ItemType, item.CanPlay = itemAlbum, true
	item.Artist, item.ArtistID = first.Artist, prefixedID("artist:", first.ArtistID)
	if item.AlbumArtURI == "" {
		item.AlbumArtURI = s.artURI(creds, first.CoverArt)
	}
	return item
}

// trackItems returns one item for each song.
func (s *server) trackItems(creds subsonic.Credentials, songs []subsonic.Song) []mediaMetadata {
	items := make([]mediaMetadata, len(songs))
	for i, sg := range songs {
		items[i] = s.trackItem(creds, sg)
	}
	return items
}

// trackItem returns the item for a song.
// It has the ID "track:" + the Subsonic ID of the song.
// The cover URL is for the user in creds.
func (s *server) trackItem(creds subsonic.Credentials, sg subsonic.Song) mediaMetadata {
	return mediaMetadata{
		ID:       "track:" + sg.ID,
		ItemType: itemTrack,
		Title:    sg.Title,
		MimeType: mimeType(sg),
		Track: trackMetadata{
			ArtistID:    prefixedID("artist:", sg.ArtistID),
			Artist:      sg.Artist,
			AlbumID:     prefixedID("album:", sg.AlbumID),
			Album:       sg.Album,
			Duration:    sg.Duration,
			AlbumArtURI: s.artURI(creds, sg.CoverArt),
			TrackNumber: sg.Track,
		},
		Properties: []property{{Name: ratingProperty, Value: strconv.Itoa(rating(sg))}},
	}
}

// ratingProperty is the name of the property with the rating of a track.
// The Sonos app shows the rating as a heart button.
// The Content Action in the Sonos developer portal must have the same name.
//
// See: https://docs.sonos.com/sonos-demo/docs/develop-ratings
const ratingProperty = "rating"

// The ratings of a track. The Content Action must have the same numbers.
const (
	ratingNotStarred = 100
	ratingStarred    = 101
)

// rating returns the rating of a song.
func rating(sg subsonic.Song) int {
	if sg.Starred != "" {
		return ratingStarred
	}
	return ratingNotStarred
}

// prefixedID returns the prefix + the Subsonic ID of an item.
// Without a Subsonic ID it returns "", because the prefix alone is the ID of no item.
func prefixedID(prefix, subsonicID string) string {
	if subsonicID == "" {
		return ""
	}
	return prefix + subsonicID
}

// sonosMimeTypes maps a type that a Subsonic server sends to the name
// that Sonos lists for the same format.
//
// See: https://docs.sonos.com/docs/supported-audio-formats
var sonosMimeTypes = map[string]string{
	"audio/x-flac": "audio/flac",
	"audio/ogg":    "application/ogg",
}

// mimeType returns the type of the audio that the player gets for a song.
func mimeType(sg subsonic.Song) string {
	// A song that Subsonic converts has the type of the stream in TranscodedContentType.
	t := cmp.Or(sg.TranscodedContentType, sg.ContentType)
	if name, ok := sonosMimeTypes[t]; ok {
		return name
	}
	return t
}

// page returns the part of the list l that a request asks for: at most count items
// from index on, and never more than maxPageSize. Tracks count before containers,
// which is the order they are sent in.
// Sonos rejects a page with more items than it asked for.
//
// See: https://docs.sonos.com/docs/add-pagination
func page(l mediaList, index, count int) mediaList {
	tracks, containers := len(l.Metadata), len(l.Collections)
	// Both numbers come from the request. They are clamped and never added,
	// so they cannot overflow or reach outside the list.
	index, count = max(index, 0), min(max(count, 0), maxPageSize)
	l.Metadata = window(l.Metadata, index, count)
	l.Collections = window(l.Collections, max(index-tracks, 0), count-len(l.Metadata))
	l.Index, l.Count, l.Total = index, len(l.Metadata)+len(l.Collections), tracks+containers
	return l
}

// window returns at most count of the items, from index on.
func window[T any](items []T, index, count int) []T {
	items = items[min(index, len(items)):]
	return items[:min(count, len(items))]
}
